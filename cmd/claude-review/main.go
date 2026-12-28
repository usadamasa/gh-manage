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
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/usadamasa/gh-manage/internal/claudereview"
)

const usage = "usage: claude-review match-paths <patterns-file>\n       claude-review verdict\n       claude-review comment\n"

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
