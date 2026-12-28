// claude-review は、共有の action claude-review (actions/claude-review) の script が呼ぶコマンド。
//
//	claude-review match-paths <patterns-file>
//	    標準入力のパス (1 行 1 つ) のうち、パターンファイルのどれかに当たるものを、重複を除いて整列して出す。
//	    終了コード: 0 は成功 (当たらなければ何も出さない)、1 はファイルを読めないかパターンが壊れている、
//	    2 は使い方の誤りかパターンが 1 つも無い。
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/usadamasa/gh-manage/internal/claudereview"
)

const usage = "usage: claude-review match-paths <patterns-file>\n"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) != 2 || args[0] != "match-paths" {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	return matchPaths(args[1], stdin, stdout, stderr)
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
