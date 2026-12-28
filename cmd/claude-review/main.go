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
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/usadamasa/gh-manage/internal/claudereview"
)

const usage = "usage: claude-review match-paths <patterns-file>\n       claude-review verdict\n"

func main() {
	os.Exit(run(os.Args[1:], os.Getenv, os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 2 && args[0] == "match-paths":
		return matchPaths(args[1], stdin, stdout, stderr)
	case len(args) == 1 && args[0] == "verdict":
		return verdict(getenv, stdout, stderr)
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
