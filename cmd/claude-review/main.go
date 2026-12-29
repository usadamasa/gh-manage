// claude-review は、共有の action claude-review (actions/claude-review) の script が呼ぶコマンド。
//
//	claude-review match-paths <patterns-file>
//	    標準入力のパス (1 行 1 つ) のうち、パターンファイルのどれかに当たるものを、重複を除いて整列して出す。
//	    終了コード: 0 は成功 (当たらなければ何も出さない)、1 はファイルを読めないかパターンが壊れている、
//	    2 は使い方の誤りかパターンが 1 つも無い。
//
//	claude-review verdict
//	    prepare と Claude の結果から、レビューとリスクをまとめた 1 行の JSON を標準出力へ出す。
//	    入力 (env): FORCED_PATHS, HIGH_RISK_PATHS, LIMIT_REASON, SKIP_REASON, CLAUDE_OUTCOME,
//	                STRUCTURED_OUTPUT_FILE (必須), EXECUTION_FILE
//	    execution_file を読めないときは warning を標準エラーへ出し、費用を null にして判定を出す。
//
//	claude-review comment
//	    判定と前のレビューから、PR に書くコメントの本文を BODY_FILE へ書き、そのあとの書き込みに使う値
//	    (risk, source, round, 隠すレビューの node ID の outdated) を 1 行の JSON で標準出力へ出す。
//	    入力 (env): REPO, PR_NUMBER, HEAD_SHA, RUN_URL, TRIGGER_LABEL, VERDICT_FILE, BODY_FILE (ここまで必須),
//	                REVIEWS_FILE (GraphQL で読んだレビューの全ページ。空なら読めなかったものとして round を null にする),
//	                MAX_ROUNDS (既定 3), MAX_BODY_CHARS (既定 65536)
//	    終了コード: 0 は成功、1 はファイルを読み書きできないかレビューの形が合わない、2 は入力の誤り。
//
//	claude-review rounds
//	    Claude を呼ぶ前に、レビューの回数が上限に達していないかを見て、proceed・limit-reason・skip-reason を GITHUB_OUTPUT へ足す。
//	    入力 (env): MAX_ROUNDS, RUN_ATTEMPT, GITHUB_OUTPUT (ここまで必須),
//	                REVIEWS_FILE (reviews API の全ページ。空なら読めなかったものとして止める)
//	    終了コード: 0 は成功 (止めるときも 0)、1 はファイルを読み書きできない、2 は入力の誤り。
//
//	claude-review prepare
//	    差分のファイル一覧と本文から、Claude を呼ぶかと、呼ぶときの prompt を決め、call-claude・skip-reason・forced-paths・
//	    high-risk-paths・prompt・schema を GITHUB_OUTPUT へ足す。
//	    入力 (env): HAS_CLAUDE_TOKEN (true / false), ACTION_DIR (high-risk-paths.txt・self-paths.txt・prompt.md・schema.json のある場所),
//	                GITHUB_OUTPUT (ここまで必須), COMPARE_FILE (compare API の応答。空なら取れなかった),
//	                DIFF_FILE (差分の本文。空なら取れなかった), MAX_FILES (既定 300), MAX_DIFF_BYTES (既定 110000),
//	                EXTRA_HIGH_RISK_PATHS, REVIEW_INSTRUCTIONS,
//	                PINS_VERIFIED (true なら、pins が出した commit が全て gh-manage の main に入っていると確かめてある)
//	    終了コード: 0 は成功 (Claude を呼ばないときも 0)、1 はファイルを読み書きできないか、パターンや応答の形が合わない、2 は入力の誤り。
//
//	claude-review pins
//	    差分が usadamasa/gh-manage の action の固定先を進めるだけなら、新しく固定する commit を 1 行ずつ標準出力へ出す。
//	    そうでなければ何も出さない。入力 (env): DIFF_FILE (差分の本文。空なら取れなかった)
//	    終了コード: 0 は成功 (何も出さないときも 0)、1 はファイルを読めない。
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/usadamasa/gh-manage/internal/claudereview"
)

const usage = "usage: claude-review match-paths <patterns-file>\n       claude-review verdict\n       claude-review comment\n       claude-review rounds\n       claude-review prepare\n       claude-review pins\n"

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 2 && args[0] == "match-paths":
		return matchPaths(args[1], stdin, stdout, stderr)
	case len(args) == 1 && args[0] == "verdict":
		return verdict(getenv, stdout, stderr)
	case len(args) == 1 && args[0] == "comment":
		return comment(getenv, stdout, stderr)
	case len(args) == 1 && args[0] == "rounds":
		return rounds(getenv, stderr)
	case len(args) == 1 && args[0] == "prepare":
		return prepare(getenv, stderr)
	case len(args) == 1 && args[0] == "pins":
		return pins(getenv, stdout, stderr)
	}
	_, _ = fmt.Fprint(stderr, usage)
	return 2
}

func verdict(getenv func(string) string, stdout, stderr io.Writer) int {
	outputFile := getenv("STRUCTURED_OUTPUT_FILE")
	if outputFile == "" {
		_, _ = fmt.Fprintln(stderr, "verdict: STRUCTURED_OUTPUT_FILE is required")
		return 2
	}
	// structured_output は環境変数に載せずファイルで受ける (Linux は環境変数 1 つを 128 KiB までに限る)
	output, err := os.ReadFile(outputFile) // #nosec G304 G703 -- action が渡すファイル
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "verdict: %v\n", err)
		return 1
	}
	in := claudereview.VerdictInput{
		ForcedPaths:      getenv("FORCED_PATHS"),
		HighRiskPaths:    getenv("HIGH_RISK_PATHS"),
		LimitReason:      getenv("LIMIT_REASON"),
		SkipReason:       getenv("SKIP_REASON"),
		ClaudeOutcome:    getenv("CLAUDE_OUTCOME"),
		StructuredOutput: strings.TrimRight(string(output), "\n"),
	}
	// 費用は記録のためだけに使う。ファイルが無いか読めないときは null にし、判定は止めない
	if executionFile := getenv("EXECUTION_FILE"); executionFile != "" {
		if execution, err := os.ReadFile(executionFile); err == nil { // #nosec G304 G703 -- action が渡すファイル
			in.Execution = execution
		}
	}
	v, usageErr := claudereview.BuildVerdict(in)
	if usageErr != nil {
		_, _ = fmt.Fprintf(stderr, "::warning::%v\n", usageErr)
	}
	line, err := claudereview.MarshalVerdict(v)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "verdict: %v\n", err)
		return 1
	}
	if _, err := stdout.Write(line); err != nil {
		_, _ = fmt.Fprintf(stderr, "verdict: %v\n", err)
		return 1
	}
	return 0
}

func matchPaths(patternsFile string, stdin io.Reader, stdout, stderr io.Writer) int {
	text, err := os.ReadFile(patternsFile) // #nosec G304 G703 -- action が渡すパターンファイル
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "match-paths: %v\n", err)
		return 1
	}
	patterns, err := claudereview.ParsePatterns(string(text))
	if errors.Is(err, claudereview.ErrNoPattern) {
		_, _ = fmt.Fprintf(stderr, "match-paths: no pattern in %s\n", patternsFile)
		return 2
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "match-paths: %s: %v\n", patternsFile, err)
		return 1
	}
	paths, err := io.ReadAll(stdin)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "match-paths: read stdin: %v\n", err)
		return 1
	}
	if matched := patterns.Match(string(paths)); len(matched) > 0 {
		if _, err := fmt.Fprintln(stdout, strings.Join(matched, "\n")); err != nil {
			_, _ = fmt.Fprintf(stderr, "match-paths: %v\n", err)
			return 1
		}
	}
	return 0
}

func comment(getenv func(string) string, stdout, stderr io.Writer) int {
	in, bodyFile, err := commentInput(getenv)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "comment: %v\n", err)
		return 2
	}
	// verdict は環境変数に載せずファイルで受ける (Linux は環境変数 1 つを 128 KiB までに限る)
	if in.Verdict, err = os.ReadFile(getenv("VERDICT_FILE")); err != nil { // #nosec G304 G703 -- action が渡すファイル
		_, _ = fmt.Fprintf(stderr, "comment: %v\n", err)
		return 1
	}
	if reviewsFile := getenv("REVIEWS_FILE"); reviewsFile != "" {
		if in.Reviews, err = os.ReadFile(reviewsFile); err != nil { // #nosec G304 G703 -- action が渡すファイル
			_, _ = fmt.Fprintf(stderr, "comment: %v\n", err)
			return 1
		}
		in.ReviewsRead = true
	}
	c, err := claudereview.BuildComment(in)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "comment: %v\n", err)
		return 1
	}
	if err := os.WriteFile(bodyFile, []byte(c.Body+"\n"), 0o600); err != nil { // #nosec G304 G703 -- action が渡すファイル
		_, _ = fmt.Fprintf(stderr, "comment: %v\n", err)
		return 1
	}
	if err := json.NewEncoder(stdout).Encode(c); err != nil {
		_, _ = fmt.Fprintf(stderr, "comment: %v\n", err)
		return 1
	}
	return 0
}

// commentInput は、環境変数から comment の入力を作る。BODY_FILE の値も返す。
func commentInput(getenv func(string) string) (claudereview.CommentInput, string, error) {
	for _, name := range []string{"REPO", "PR_NUMBER", "HEAD_SHA", "RUN_URL", "TRIGGER_LABEL", "VERDICT_FILE", "BODY_FILE"} {
		if getenv(name) == "" {
			return claudereview.CommentInput{}, "", fmt.Errorf("%s is required", name)
		}
	}
	in := claudereview.CommentInput{
		Repo: getenv("REPO"), PR: getenv("PR_NUMBER"), SHA: getenv("HEAD_SHA"), RunURL: getenv("RUN_URL"),
		Label: getenv("TRIGGER_LABEL"),
	}
	var err error
	if in.MaxRounds, err = positiveInt(getenv, "MAX_ROUNDS", 3); err != nil {
		return claudereview.CommentInput{}, "", err
	}
	if in.MaxBodyChars, err = positiveInt(getenv, "MAX_BODY_CHARS", 65536); err != nil {
		return claudereview.CommentInput{}, "", err
	}
	return in, getenv("BODY_FILE"), nil
}

// positiveInt は、1 以上の整数の環境変数を読む。空なら既定の値を返す。
func positiveInt(getenv func(string) string, name string, fallback int) (int, error) {
	text := getenv(name)
	if text == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(text)
	if err != nil || value < 1 || text[0] < '1' || text[0] > '9' {
		return 0, fmt.Errorf("%s must be a positive integer: %s", name, text)
	}
	return value, nil
}

func rounds(getenv func(string) string, stderr io.Writer) int {
	in := claudereview.RoundsInput{}
	var err error
	if in.MaxRounds, err = requiredPositiveInt(getenv, "MAX_ROUNDS"); err == nil {
		in.RunAttempt, err = requiredPositiveInt(getenv, "RUN_ATTEMPT")
	}
	if err == nil && getenv("GITHUB_OUTPUT") == "" {
		err = errors.New("GITHUB_OUTPUT is required")
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "rounds: %v\n", err)
		return 2
	}
	if in.Reviews, in.ReviewsRead, err = readOptional(getenv("REVIEWS_FILE")); err != nil {
		_, _ = fmt.Fprintf(stderr, "rounds: %v\n", err)
		return 1
	}
	if err := appendOutput(getenv("GITHUB_OUTPUT"), claudereview.CheckRounds(in).Outputs()); err != nil {
		_, _ = fmt.Fprintf(stderr, "rounds: %v\n", err)
		return 1
	}
	return 0
}

func prepare(getenv func(string) string, stderr io.Writer) int {
	in, err := prepareInput(getenv)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "prepare: %v\n", err)
		return 2
	}
	fail := func(err error) int {
		_, _ = fmt.Fprintf(stderr, "prepare: %v\n", err)
		return 1
	}
	if in.Compare, in.CompareRead, err = readOptional(getenv("COMPARE_FILE")); err != nil {
		return fail(err)
	}
	if in.Diff, in.DiffRead, err = readOptional(getenv("DIFF_FILE")); err != nil {
		return fail(err)
	}
	dir := getenv("ACTION_DIR")
	texts := map[string]*string{
		"high-risk-paths.txt": &in.HighRiskPatterns, "self-paths.txt": &in.SelfPatterns, "prompt.md": &in.PromptTemplate,
	}
	for name, to := range texts {
		data, err := os.ReadFile(filepath.Join(dir, name)) // #nosec G304 G703 -- action のディレクトリのファイル
		if err != nil {
			return fail(err)
		}
		*to = string(data)
	}
	if in.Schema, err = os.ReadFile(filepath.Join(dir, "schema.json")); err != nil { // #nosec G304 G703 -- action のディレクトリのファイル
		return fail(err)
	}
	if in.Nonce, err = randomHex(); err != nil {
		return fail(err)
	}
	prepared, err := claudereview.Prepare(in)
	if err != nil {
		return fail(err)
	}
	var out strings.Builder
	var randErr error
	delimiter := func() string {
		text, err := randomHex()
		if err != nil {
			randErr = err
		}
		return "CLAUDE_REVIEW_EOF_" + text
	}
	if err := prepared.WriteOutputs(&out, delimiter); err != nil {
		return fail(err)
	}
	if randErr != nil {
		return fail(randErr)
	}
	if err := appendOutput(getenv("GITHUB_OUTPUT"), out.String()); err != nil {
		return fail(err)
	}
	return 0
}

func pins(getenv func(string) string, stdout, stderr io.Writer) int {
	diff, _, err := readOptional(getenv("DIFF_FILE"))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "pins: %v\n", err)
		return 1
	}
	commits, _ := claudereview.PinCommits(diff)
	for _, commit := range commits {
		_, _ = fmt.Fprintln(stdout, commit)
	}
	return 0
}

// prepareInput は、環境変数から prepare の入力を作る。ファイルの中身と乱数は入れない。
func prepareInput(getenv func(string) string) (claudereview.PrepareInput, error) {
	for _, name := range []string{"HAS_CLAUDE_TOKEN", "ACTION_DIR", "GITHUB_OUTPUT"} {
		if getenv(name) == "" {
			return claudereview.PrepareInput{}, fmt.Errorf("%s is required", name)
		}
	}
	in := claudereview.PrepareInput{
		HasClaudeToken:     getenv("HAS_CLAUDE_TOKEN") == "true",
		ExtraHighRiskPaths: getenv("EXTRA_HIGH_RISK_PATHS"),
		ReviewInstructions: getenv("REVIEW_INSTRUCTIONS"),
		PinsVerified:       getenv("PINS_VERIFIED") == "true",
	}
	var err error
	if in.MaxFiles, err = positiveInt(getenv, "MAX_FILES", 300); err != nil {
		return claudereview.PrepareInput{}, err
	}
	if in.MaxDiffBytes, err = positiveInt(getenv, "MAX_DIFF_BYTES", 110000); err != nil {
		return claudereview.PrepareInput{}, err
	}
	return in, nil
}

func requiredPositiveInt(getenv func(string) string, name string) (int, error) {
	if getenv(name) == "" {
		return 0, fmt.Errorf("%s is required", name)
	}
	return positiveInt(getenv, name, 0)
}

// readOptional は、path のファイルを読む。path が空なら、読めなかったものとして false を返す。
func readOptional(path string) ([]byte, bool, error) {
	if path == "" {
		return nil, false, nil
	}
	data, err := os.ReadFile(path) // #nosec G304 G703 -- action が渡すファイル
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

// appendOutput は、GITHUB_OUTPUT のファイルの末尾に text を足す。
func appendOutput(path, text string) error {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) // #nosec G304 G703 -- runner が渡すファイル
	if err != nil {
		return err
	}
	if _, err := file.WriteString(text); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

// randomHex は、128 bit の乱数を 16 進の 32 文字で返す。
func randomHex() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}
