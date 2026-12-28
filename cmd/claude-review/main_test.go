package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	valid := write("valid.txt", "# comment\n^a/\n^b/\n")
	empty := write("empty.txt", "# comment only\n\n")
	broken := write("broken.txt", "^plugins/(\n")

	tests := []struct {
		name       string
		args       []string
		stdin      string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{
			name:       "当たったパスを 1 行ずつ出す",
			args:       []string{"match-paths", valid},
			stdin:      "b/2\nc/3\na/1\n",
			wantStdout: "a/1\nb/2\n",
		},
		{
			name:  "当たらなければ何も出さずに 0",
			args:  []string{"match-paths", valid},
			stdin: "c/3\n",
		},
		{
			name:       "パターンが 1 つも無いファイルは 2 (全部を low 側へ通さない)",
			args:       []string{"match-paths", empty},
			stdin:      "a/1\n",
			wantCode:   2,
			wantStderr: "match-paths: no pattern in " + empty,
		},
		{
			name:       "壊れたパターンは 1 で、何も出さない",
			args:       []string{"match-paths", broken},
			stdin:      "plugins/x\n",
			wantCode:   1,
			wantStderr: "match-paths: " + broken,
		},
		{
			name:       "パターンファイルを読めなければ 1",
			args:       []string{"match-paths", filepath.Join(dir, "missing.txt")},
			stdin:      "a/1\n",
			wantCode:   1,
			wantStderr: "match-paths: ",
		},
		{name: "引数が無ければ使い方を出して 2", args: nil, wantCode: 2, wantStderr: usage},
		{name: "パターンファイルが無ければ 2", args: []string{"match-paths"}, wantCode: 2, wantStderr: usage},
		{name: "知らないサブコマンドは 2", args: []string{"unknown", valid}, wantCode: 2, wantStderr: usage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tt.args, strings.NewReader(tt.stdin), &stdout, &stderr)
			if code != tt.wantCode {
				t.Errorf("code = %d, want %d (stderr: %s)", code, tt.wantCode, stderr.String())
			}
			if stdout.String() != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", stdout.String(), tt.wantStdout)
			}
			if !strings.HasPrefix(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want the prefix %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}
