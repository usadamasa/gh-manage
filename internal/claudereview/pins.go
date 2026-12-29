package claudereview

import (
	"regexp"
	"slices"
	"strings"
)

// PinSectionHeading は、確かめた固定先だけの差分のときに prompt へ足す節の見出し。prompt.md が low の条件でこの節を指す。
const PinSectionHeading = "## gh-manage の固定先の更新"

const pinSection = PinSectionHeading + "\n\n" +
	"この差分が変えるのは `usadamasa/gh-manage` の action の参照 (`uses:` の行と `actions.lock` の固定先) だけで、" +
	"新しい固定先の commit が gh-manage の main に入っていることを、claude-review が確かめた。"

var (
	pinFileHeader   = regexp.MustCompile(`^diff --git a/(\S+) b/(\S+)$`)
	pinWorkflowPath = regexp.MustCompile(`^\.github/workflows/[^/]+\.ya?ml$`)
	pinLockPath     = regexp.MustCompile(`^\.github/(workflows/)?actions\.lock$`)

	pinUsesLine   = regexp.MustCompile(`^\s*(- )?uses: usadamasa/gh-manage/[\w./-]+@[\w.-]+$`)
	pinLockKey    = regexp.MustCompile(`^\s+'([^']+)':$`)
	pinOwnKey     = regexp.MustCompile(`^usadamasa/gh-manage@[\w.-]+$`)
	pinLockRef    = regexp.MustCompile(`^\s+ref: '[\w.-]+'$`)
	pinLockCommit = regexp.MustCompile(`^\s+commit: 'sha1-([0-9a-f]{40})'$`)
	pinLockUse    = regexp.MustCompile(`^\s+- 'usadamasa/gh-manage@[\w.-]+'$`)
)

// pinScan は、差分を 1 行ずつ読む間の状態。
type pinScan struct {
	lock           bool   // 今のファイルが actions.lock か
	path           string // 今のファイル
	inHunk         bool
	key            string // 今の hunk で最後に見た actions.lock の key。commit の行がどの action のものかを決める
	added, removed int    // 今のファイルの、足した行と消した行の数
	commits        []string
}

// PinCommits は、差分が usadamasa/gh-manage の action の固定先を進めるだけなら、新しく固定する commit を返す。
// 見るのは変わった行の形だけ。commit が gh-manage のものかは、呼び出し側が確かめる。
// 認めるのは、workflow の `uses: usadamasa/gh-manage/...@ref` の行の置き換えと、actions.lock の gh-manage の key・ref・commit・
// 参照の一覧の行の置き換えだけ。ファイルの追加・削除・rename・mode の変更と、どの action のものか決まらない commit の行は認めない。
func PinCommits(diff []byte) ([]string, bool) {
	var scan pinScan
	for line := range strings.SplitSeq(strings.TrimRight(string(diff), "\n"), "\n") {
		if !scan.read(line) {
			return nil, false
		}
	}
	if !scan.balanced() || len(scan.commits) == 0 {
		return nil, false
	}
	return scan.commits, true
}

func (s *pinScan) balanced() bool { return s.added == s.removed }

func (s *pinScan) read(line string) bool {
	if match := pinFileHeader.FindStringSubmatch(line); match != nil {
		return s.startFile(match[1], match[2])
	}
	switch {
	case s.path == "":
		return false
	case strings.HasPrefix(line, "@@ "):
		s.inHunk, s.key = true, ""
		return true
	case !s.inHunk:
		return strings.HasPrefix(line, "index ") || line == "--- a/"+s.path || line == "+++ b/"+s.path
	case line == "" || strings.HasPrefix(line, " "):
		s.seeKey(line)
		return true
	case strings.HasPrefix(line, "+"):
		s.added++
		return s.changed(line[1:], true)
	case strings.HasPrefix(line, "-"):
		s.removed++
		return s.changed(line[1:], false)
	}
	return false
}

func (s *pinScan) startFile(from, to string) bool {
	if !s.balanced() || from != to {
		return false
	}
	lock := pinLockPath.MatchString(to)
	if !lock && !pinWorkflowPath.MatchString(to) {
		return false
	}
	*s = pinScan{lock: lock, path: to, commits: s.commits}
	return true
}

func (s *pinScan) seeKey(line string) {
	if match := pinLockKey.FindStringSubmatch(strings.TrimPrefix(line, " ")); s.lock && match != nil {
		s.key = match[1]
	}
}

// changed は、足した行か消した行 (先頭の記号を除いたもの) が、gh-manage の固定先の行かを返す。
func (s *pinScan) changed(text string, added bool) bool {
	if !s.lock {
		return pinUsesLine.MatchString(text)
	}
	if match := pinLockKey.FindStringSubmatch(text); match != nil {
		s.key = match[1]
		return pinOwnKey.MatchString(s.key)
	}
	if pinLockUse.MatchString(text) {
		return true
	}
	if !pinOwnKey.MatchString(s.key) {
		return false
	}
	if match := pinLockCommit.FindStringSubmatch(text); match != nil {
		if added && !slices.Contains(s.commits, match[1]) {
			s.commits = append(s.commits, match[1])
		}
		return true
	}
	return pinLockRef.MatchString(text)
}
