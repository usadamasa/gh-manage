package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const pinOnlyDiff = "diff --git a/.github/workflows/actions.lock b/.github/workflows/actions.lock\n" +
	"index 01309ec..1dd77a4 100644\n--- a/.github/workflows/actions.lock\n+++ b/.github/workflows/actions.lock\n" +
	"@@ -58,7 +58,7 @@ dependencies:\n     'usadamasa/gh-manage@main':\n         ref: 'main'\n" +
	"-        commit: 'sha1-a1eaecb61497f618b5c27103d859b0a50e4c325a'\n" +
	"+        commit: 'sha1-6b810bddc2746c17ecf372b0c15069bca4f7099d'\n"

func TestRunPins(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	tests := []struct {
		name       string
		diffFile   string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "固定先だけの差分は、新しい commit を 1 行ずつ出す", diffFile: write("pin.diff", pinOnlyDiff), wantStdout: "6b810bddc2746c17ecf372b0c15069bca4f7099d\n"},
		{name: "ほかの行も変わる差分は、何も出さずに 0", diffFile: write("other.diff", pinOnlyDiff+"+        owner_id: 1\n")},
		{name: "DIFF_FILE が空なら、差分を取れなかったものとして何も出さずに 0"},
		{name: "DIFF_FILE を読めなければ 1", diffFile: filepath.Join(dir, "missing.diff"), wantCode: 1, wantStderr: "pins: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			getenv := func(name string) string { return map[string]string{"DIFF_FILE": tt.diffFile}[name] }
			code := run([]string{"pins"}, getenv, strings.NewReader(""), &stdout, &stderr)
			if code != tt.wantCode || stdout.String() != tt.wantStdout || !strings.HasPrefix(stderr.String(), tt.wantStderr) ||
				(tt.wantStderr == "") != (stderr.Len() == 0) {
				t.Errorf("code = %d, stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
			}
		})
	}
}

func TestRunPreparePinsVerified(t *testing.T) {
	const lock = ".github/workflows/actions.lock"
	dir := t.TempDir()
	for name, content := range map[string]string{
		"high-risk-paths.txt": "^\\.github/\n", "self-paths.txt": "^\\.github/workflows/actions\\.lock$\n",
		"prompt.md": "差分は <diff> の中、一覧は <high-risk-paths> の中にある。\n", "schema.json": "{}\n",
		"compare.json": `{"files":[{"filename":"` + lock + `"}]}`, "pr.diff": pinOnlyDiff,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct {
		verified   string
		wantForced string
	}{
		{verified: "true"},
		{verified: "false", wantForced: lock},
		{verified: "", wantForced: lock},
		{verified: "1", wantForced: lock},
	} {
		t.Run("PINS_VERIFIED="+tt.verified, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "github_output")
			env := map[string]string{
				"HAS_CLAUDE_TOKEN": "true", "ACTION_DIR": dir, "GITHUB_OUTPUT": output, "PINS_VERIFIED": tt.verified,
				"COMPARE_FILE": filepath.Join(dir, "compare.json"), "DIFF_FILE": filepath.Join(dir, "pr.diff"),
			}
			var stdout, stderr bytes.Buffer
			if code := run([]string{"prepare"}, func(name string) string { return env[name] }, strings.NewReader(""), &stdout, &stderr); code != 0 {
				t.Fatalf("code = %d (stderr: %s)", code, stderr.String())
			}
			got, err := os.ReadFile(output) // #nosec G304 -- テストが作ったファイル
			if err != nil {
				t.Fatal(err)
			}
			// forced-paths<<区切り / 値 / 区切り。値が空なら 2 行目は空行
			_, rest, found := strings.Cut(string(got), "forced-paths<<")
			lines := strings.SplitN(rest, "\n", 3)
			if !found || len(lines) != 3 {
				t.Fatalf("出力 = %q", got)
			}
			if lines[1] != tt.wantForced {
				t.Errorf("forced-paths = %q, want %q", lines[1], tt.wantForced)
			}
		})
	}
}
