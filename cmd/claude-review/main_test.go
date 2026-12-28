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
			code := run(tt.args, func(string) string { return "" }, strings.NewReader(tt.stdin), &stdout, &stderr)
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

func TestRunVerdict(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	review := `{"summary":"s","findings":[],"risk":"low","risk_reason":"r"}`
	output := write("structured-output.txt", review+"\n")
	empty := write("empty.txt", "")
	execution := write("execution.json", `[{"type":"result","total_cost_usd":0.5,"num_turns":2,"duration_ms":3}]`)
	broken := write("broken.json", `[{"type":`)
	const usageNull = `"cost_usd":null,"num_turns":null,"duration_ms":null,"model":null}` + "\n"

	tests := []struct {
		name       string
		env        map[string]string
		wantCode   int
		wantStdout string // 標準出力に含まれる部分
		wantStderr string // 標準エラーの先頭
	}{
		{
			name:       "ファイルの structured_output (末尾の改行つき) を読み、1 行の JSON を出す",
			env:        map[string]string{"STRUCTURED_OUTPUT_FILE": output, "CLAUDE_OUTCOME": "success", "HIGH_RISK_PATHS": "a\nb"},
			wantStdout: `{"risk":"low","source":"claude","risk_reason":"r","claude_risk":"low","summary":"s","findings":[],"paths":["a","b"],"review_error":"",` + usageNull,
		},
		{
			name:       "空のファイルは high の error",
			env:        map[string]string{"STRUCTURED_OUTPUT_FILE": empty, "CLAUDE_OUTCOME": "success"},
			wantStdout: `{"risk":"high","source":"error","risk_reason":"Claude の structured_output が空",`,
		},
		{
			name:       "自己変更パスと上限の理由を env から読む",
			env:        map[string]string{"STRUCTURED_OUTPUT_FILE": output, "CLAUDE_OUTCOME": "success", "FORCED_PATHS": "x", "LIMIT_REASON": "上限"},
			wantStdout: `{"risk":"high","source":"limit","risk_reason":"上限","claude_risk":null,`,
		},
		{
			name:       "execution_file から費用を取る",
			env:        map[string]string{"STRUCTURED_OUTPUT_FILE": output, "CLAUDE_OUTCOME": "success", "EXECUTION_FILE": execution},
			wantStdout: `"cost_usd":0.5,"num_turns":2,"duration_ms":3,"model":null}` + "\n",
		},
		{
			name:       "execution_file が壊れていれば warning を出し、費用を null にして 0 で終える",
			env:        map[string]string{"STRUCTURED_OUTPUT_FILE": output, "CLAUDE_OUTCOME": "success", "EXECUTION_FILE": broken},
			wantStdout: `{"risk":"low","source":"claude",`,
			wantStderr: "::warning::failed to read the execution file",
		},
		{
			name:       "execution_file が無ければ warning も出さず、費用は null",
			env:        map[string]string{"STRUCTURED_OUTPUT_FILE": output, "CLAUDE_OUTCOME": "success", "EXECUTION_FILE": filepath.Join(dir, "missing.json")},
			wantStdout: usageNull,
		},
		{name: "STRUCTURED_OUTPUT_FILE が無ければ 2", env: map[string]string{}, wantCode: 2, wantStderr: "verdict: STRUCTURED_OUTPUT_FILE is required"},
		{
			name:       "STRUCTURED_OUTPUT_FILE を読めなければ 1 で、判定を出さない",
			env:        map[string]string{"STRUCTURED_OUTPUT_FILE": filepath.Join(dir, "missing.txt")},
			wantCode:   1,
			wantStderr: "verdict: ",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run([]string{"verdict"}, func(name string) string { return tt.env[name] }, strings.NewReader(""), &stdout, &stderr)
			if code != tt.wantCode {
				t.Errorf("code = %d, want %d (stderr: %s)", code, tt.wantCode, stderr.String())
			}
			if !strings.Contains(stdout.String(), tt.wantStdout) || (tt.wantStdout == "" && stdout.Len() != 0) {
				t.Errorf("stdout = %q, want it to contain %q", stdout.String(), tt.wantStdout)
			}
			if !strings.HasPrefix(stderr.String(), tt.wantStderr) || (tt.wantStderr == "" && stderr.Len() != 0) {
				t.Errorf("stderr = %q, want the prefix %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}
