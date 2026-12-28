// Package claudereview は、共有の action claude-review (actions/claude-review) の判定を持つ。
// 標準ライブラリだけを使う (action は配布したバイナリを token のある job で動かす)。
package claudereview

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// ErrNoPattern は、パターンファイルにパターンが 1 つも無いことを表す。
// 一覧が空のまま照合すると全てのパスが当たらず、low 側へ通るので、呼び出し側が止める。
var ErrNoPattern = errors.New("no pattern")

// Patterns は、パスに当てる正規表現の並び。どれか 1 つに当たれば当たりとする。
type Patterns []*regexp.Regexp

// ParsePatterns は、1 行 1 つの正規表現を読む。空白だけの行と、空白の後が # で始まる行は読まない。
// 大文字小文字は区別しない (macOS の既定のファイルシステムでは .Claude/ も .claude/ として読まれる)。
// 壊れたパターンはエラーにする (照合を飛ばして low 側へ通さない)。
func ParsePatterns(text string) (Patterns, error) {
	var patterns Patterns
	for _, line := range splitLines(text) {
		if rest := strings.TrimLeft(line, " \t\n\v\f\r"); rest == "" || strings.HasPrefix(rest, "#") {
			continue
		}
		re, err := regexp.Compile("(?i)" + line)
		if err != nil {
			return nil, fmt.Errorf("pattern %q: %w", line, err)
		}
		patterns = append(patterns, re)
	}
	if len(patterns) == 0 {
		return nil, ErrNoPattern
	}
	return patterns, nil
}

// Match は、paths (1 行 1 つ) のうちパターンのどれかに当たるものを、重複を除いて byte 順に並べて返す。
func (p Patterns) Match(paths string) []string {
	var matched []string
	for _, path := range splitLines(paths) {
		if p.matches(path) {
			matched = append(matched, path)
		}
	}
	// 当たった行の末尾に並ぶ空行は捨てる (match-paths.sh は command substitution で受けていた)
	for len(matched) > 0 && matched[len(matched)-1] == "" {
		matched = matched[:len(matched)-1]
	}
	slices.Sort(matched)
	return slices.Compact(matched)
}

func (p Patterns) matches(path string) bool {
	for _, re := range p {
		if re.MatchString(path) {
			return true
		}
	}
	return false
}

// splitLines は、末尾の改行の後に空の行を作らずに行へ分ける。
func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}
