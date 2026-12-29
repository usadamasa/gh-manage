package claudereview

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	oldPin = "a1eaecb61497f618b5c27103d859b0a50e4c325a"
	newPin = "6b810bddc2746c17ecf372b0c15069bca4f7099d"
)

func readPinDiff(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "pins", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// actions.lock の hunk。body は hunk の行 (先頭の 1 文字が ' ' '-' '+')
func lockDiff(body ...string) string {
	return "diff --git a/.github/workflows/actions.lock b/.github/workflows/actions.lock\n" +
		"index 01309ec..1dd77a4 100644\n--- a/.github/workflows/actions.lock\n+++ b/.github/workflows/actions.lock\n" +
		"@@ -58,7 +58,7 @@ dependencies:\n" + strings.Join(body, "\n") + "\n"
}

func workflowDiff(path string, body ...string) string {
	return "diff --git a/" + path + " b/" + path + "\n" +
		"index e990917..1327090 100644\n--- a/" + path + "\n+++ b/" + path + "\n" +
		"@@ -37,7 +37,7 @@ jobs:\n" + strings.Join(body, "\n") + "\n"
}

func TestPinCommitsAcceptsRealDistributionDiffs(t *testing.T) {
	for _, name := range []string{"tag-ref.diff", "main-ref.diff"} {
		t.Run(name, func(t *testing.T) {
			commits, ok := PinCommits([]byte(readPinDiff(t, name)))
			if !ok || !slices.Equal(commits, []string{newPin}) {
				t.Errorf("commits = %v, ok = %v", commits, ok)
			}
		})
	}
}

func TestPinCommits(t *testing.T) {
	ghKey := "     'usadamasa/gh-manage@main':"
	ghRef := "         ref: 'main'"
	pinLines := []string{ghKey, ghRef, "-        commit: 'sha1-" + oldPin + "'", "+        commit: 'sha1-" + newPin + "'"}
	pin := lockDiff(pinLines...)
	usesOld := "-      - uses: usadamasa/gh-manage/actions/setup-nix@v2026.1228.2"
	usesNew := "+      - uses: usadamasa/gh-manage/actions/setup-nix@v2026.1229.2"

	tests := []struct {
		name string
		diff string
		want []string // nil なら、固定先を進めるだけの差分ではない
	}{
		{name: "lock の commit だけ", diff: pin, want: []string{newPin}},
		{
			name: "uses の参照と lock",
			diff: pin + workflowDiff(".github/workflows/ci.yml", "       steps:", usesOld, usesNew),
			want: []string{newPin},
		},
		{
			name: "固定先が 2 つなら、出てきた順に重複なく返す",
			diff: lockDiff(append(pinLines,
				"     'usadamasa/gh-manage@v2026.1228.9':", "         ref: 'v2026.1228.9'",
				"-        commit: 'sha1-"+oldPin+"'", "+        commit: 'sha1-"+strings.Repeat("c", 40)+"'",
				"     'usadamasa/gh-manage@v1':", "         ref: 'v1'",
				"-        commit: 'sha1-"+oldPin+"'", "+        commit: 'sha1-"+newPin+"'")...),
			want: []string{newPin, strings.Repeat("c", 40)},
		},
		{name: "実物: ほかの action の固定先も変わる", diff: readPinDiff(t, "with-other-action.diff")},
		{name: "空の差分", diff: ""},
		{name: "uses の参照だけで、lock の commit が変わらない", diff: workflowDiff(".github/workflows/ci.yml", usesOld, usesNew)},
		{
			name: "ほかの action の commit",
			diff: lockDiff("     'actions/checkout@v7.0.1':", "         ref: 'v7.0.1'",
				"-        commit: 'sha1-"+oldPin+"'", "+        commit: 'sha1-"+newPin+"'"),
		},
		{
			name: "名前が gh-manage で始まる別のリポジトリ",
			diff: lockDiff("     'usadamasa/gh-manage-fork@main':", "         ref: 'main'",
				"-        commit: 'sha1-"+oldPin+"'", "+        commit: 'sha1-"+newPin+"'"),
		},
		{
			name: "hunk に key の行が無く、どの action の commit か決まらない",
			diff: lockDiff(ghRef, "-        commit: 'sha1-"+oldPin+"'", "+        commit: 'sha1-"+newPin+"'"),
		},
		{
			name: "key の行は前の hunk にあるだけ",
			diff: pin + "@@ -80,3 +80,3 @@\n-        commit: 'sha1-" + oldPin + "'\n+        commit: 'sha1-" + newPin + "'\n",
		},
		{
			name: "commit が 40 桁の 16 進でない",
			diff: lockDiff(ghKey, ghRef, "-        commit: 'sha1-"+oldPin+"'", "+        commit: 'sha1-main'"),
		},
		{
			name: "lock に gh-manage 以外の行を足す",
			diff: lockDiff(append(pinLines, "+        owner_id: 1")...),
		},
		{
			name: "別の owner の action へ変える",
			diff: pin + workflowDiff(".github/workflows/ci.yml", usesOld, "+      - uses: someone/gh-manage/actions/setup-nix@v2026.1229.2"),
		},
		{
			name: "uses 以外の行も変わる",
			diff: pin + workflowDiff(".github/workflows/ci.yml", usesOld, usesNew, "-          cache: true", "+          cache: false"),
		},
		{
			name: "uses の行の後ろに何か付く",
			diff: pin + workflowDiff(".github/workflows/ci.yml", usesOld, usesNew+" # && curl"),
		},
		{
			name: "uses の行を足すだけ",
			diff: pin + workflowDiff(".github/workflows/ci.yml", usesNew),
		},
		{
			name: "workflow の外のファイル",
			diff: pin + workflowDiff("scripts/ci.yml", usesOld, usesNew),
		},
		{
			name: "composite action のファイル",
			diff: pin + workflowDiff(".github/actions/setup/action.yml", usesOld, usesNew),
		},
		{
			name: "ファイルを足す",
			diff: pin + "diff --git a/.github/workflows/new.yml b/.github/workflows/new.yml\nnew file mode 100644\n" +
				"index 0000000..1327090\n--- /dev/null\n+++ b/.github/workflows/new.yml\n@@ -0,0 +1 @@\n" + usesNew + "\n",
		},
		{
			name: "ファイルの名前を変える",
			diff: pin + "diff --git a/.github/workflows/a.yml b/.github/workflows/b.yml\nsimilarity index 100%\n" +
				"rename from .github/workflows/a.yml\nrename to .github/workflows/b.yml\n",
		},
		{
			name: "mode を変える",
			diff: pin + "diff --git a/.github/workflows/a.yml b/.github/workflows/a.yml\nold mode 100644\nnew mode 100755\n",
		},
		{name: "diff --git の前に行がある", diff: "+        commit: 'sha1-" + newPin + "'\n" + pin},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			commits, ok := PinCommits([]byte(tt.diff))
			if ok != (tt.want != nil) || !slices.Equal(commits, tt.want) {
				t.Errorf("commits = %v, ok = %v, want %v", commits, ok, tt.want)
			}
		})
	}
}

func TestPrepareLiftsSelfPathsForVerifiedPins(t *testing.T) {
	files := []string{".github/workflows/actions.lock", ".github/workflows/claude-review.yaml"}
	pinDiff := readPinDiff(t, "tag-ref.diff")
	const heading = "## gh-manage の固定先の更新"

	tests := []struct {
		name       string
		diff       string
		verified   bool
		wantForced string
		wantNote   bool
	}{
		{name: "確かめた固定先だけの差分は、自己変更パスで固定しない", diff: pinDiff, verified: true, wantNote: true},
		{name: "commit を確かめていなければ固定する", diff: pinDiff, wantForced: ".github/workflows/claude-review.yaml"},
		{
			name: "確かめたと渡されても、固定先だけの差分でなければ固定する", verified: true,
			diff:       pinDiff + workflowDiff(".github/workflows/claude-review.yaml", "-          max-rounds: 3", "+          max-rounds: 9"),
			wantForced: ".github/workflows/claude-review.yaml",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := prepareInput(t, tt.diff, files...)
			in.PinsVerified = tt.verified
			p := prepared(t, in)
			if p.ForcedPaths != tt.wantForced {
				t.Errorf("forced = %q, want %q", p.ForcedPaths, tt.wantForced)
			}
			if !strings.Contains(p.HighRiskPaths, ".github/workflows/claude-review.yaml") {
				t.Errorf("high-risk = %q", p.HighRiskPaths)
			}
			// 差分の中の文字列は数えない
			instructions := p.Prompt[:strings.LastIndex(p.Prompt, "\n<high-risk-paths-"+testNonce+">\n")]
			if got := strings.Contains(instructions, heading); got != tt.wantNote {
				t.Errorf("prompt の節 = %v, want %v", got, tt.wantNote)
			}
		})
	}
}

// prompt.md が low の条件で指す節の名前は、Prepare が足す節の名前と同じ
func TestPromptNamesPinSection(t *testing.T) {
	if !strings.Contains(readAction(t, "prompt.md"), "「gh-manage の固定先の更新」の節") {
		t.Error("prompt.md が「gh-manage の固定先の更新」の節を指していない")
	}
}
