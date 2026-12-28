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

func TestRunComment(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	verdict := write("verdict.txt", `{"risk":"low","source":"claude","risk_reason":"r","claude_risk":"low","summary":"s","findings":[],"paths":[],"review_error":""}`+"\n")
	reviews := write("reviews.json", `[{"data":{"repository":{"pullRequest":{"reviews":{"nodes":[`+
		`{"id":"R1","viewerDidAuthor":true,"isMinimized":false,"body":"<!-- claude-review -->\nold"}]}}}}}]`)
	brokenReviews := write("broken-reviews.json", `{"data":null}`)
	base := func(edit func(env map[string]string)) map[string]string {
		env := map[string]string{
			"REPO": "owner/repo", "PR_NUMBER": "7", "HEAD_SHA": strings.Repeat("2", 40), "RUN_URL": "https://example.invalid/run",
			"TRIGGER_LABEL": "claude-review", "VERDICT_FILE": verdict, "REVIEWS_FILE": reviews, "BODY_FILE": filepath.Join(dir, "review.md"),
		}
		edit(env)
		return env
	}

	tests := []struct {
		name       string
		env        map[string]string
		wantCode   int
		wantStdout string
		wantBody   []string // 本文に含まれる部分。nil なら本文を書かない
		wantStderr string   // 標準エラーの先頭
	}{
		{
			name:       "本文を BODY_FILE へ書き、書き込みに使う値を 1 行の JSON で出す",
			env:        base(func(map[string]string) {}),
			wantStdout: `{"risk":"low","source":"claude","round":2,"outdated":["R1"]}` + "\n",
			wantBody:   []string{"<!-- claude-review -->\n### claude-review ", "> s\n", `"round":2,"max_rounds":3,`, "\n-->\n"},
		},
		{
			name:       "REVIEWS_FILE が空なら、round を null にして書く",
			env:        base(func(env map[string]string) { env["REVIEWS_FILE"] = "" }),
			wantStdout: `{"risk":"low","source":"claude","round":null,"outdated":[]}` + "\n",
			wantBody:   []string{`"round":null,"max_rounds":3,`},
		},
		{
			name:       "MAX_ROUNDS と MAX_BODY_CHARS を env から読む",
			env:        base(func(env map[string]string) { env["MAX_ROUNDS"], env["MAX_BODY_CHARS"] = "5", "300" }),
			wantStdout: `{"risk":"low","source":"claude","round":2,"outdated":["R1"]}` + "\n",
			wantBody:   []string{`"truncated":true,"round":2,"max_rounds":5,`},
		},
		{
			name:       "空の verdict は high の error として書く",
			env:        base(func(env map[string]string) { env["VERDICT_FILE"] = write("empty.txt", "") }),
			wantStdout: `{"risk":"high","source":"error","round":2,"outdated":["R1"]}` + "\n",
			wantBody:   []string{"> レビューを得られなかった: レビューの job から結果を受け取れなかった\n"},
		},
		{
			name:     "VERDICT_FILE を読めなければ 1 で、何も書かない",
			env:      base(func(env map[string]string) { env["VERDICT_FILE"] = filepath.Join(dir, "missing.txt") }),
			wantCode: 1, wantStderr: "comment: ",
		},
		{
			name:     "REVIEWS_FILE の形が合わなければ 1 で、何も書かない",
			env:      base(func(env map[string]string) { env["REVIEWS_FILE"] = brokenReviews }),
			wantCode: 1, wantStderr: "comment: unexpected shape of the reviews",
		},
		{
			name:     "TRIGGER_LABEL が無ければ 2",
			env:      base(func(env map[string]string) { delete(env, "TRIGGER_LABEL") }),
			wantCode: 2, wantStderr: "comment: TRIGGER_LABEL is required",
		},
		{
			name:     "BODY_FILE が無ければ 2",
			env:      base(func(env map[string]string) { delete(env, "BODY_FILE") }),
			wantCode: 2, wantStderr: "comment: BODY_FILE is required",
		},
	}
	for _, value := range []string{"0", "x", "-1", "1.5", "01", "+1"} {
		for _, name := range []string{"MAX_ROUNDS", "MAX_BODY_CHARS"} {
			tests = append(tests, struct {
				name       string
				env        map[string]string
				wantCode   int
				wantStdout string
				wantBody   []string
				wantStderr string
			}{
				name:     name + " が 1 以上の整数でなければ 2: " + value,
				env:      base(func(env map[string]string) { env[name] = value }),
				wantCode: 2, wantStderr: "comment: " + name + " must be a positive integer: " + value,
			})
		}
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bodyFile := filepath.Join(dir, "review.md")
			if err := os.Remove(bodyFile); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			code := run([]string{"comment"}, func(name string) string { return tt.env[name] }, strings.NewReader(""), &stdout, &stderr)
			if code != tt.wantCode {
				t.Errorf("code = %d, want %d (stderr: %s)", code, tt.wantCode, stderr.String())
			}
			if stdout.String() != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", stdout.String(), tt.wantStdout)
			}
			if !strings.HasPrefix(stderr.String(), tt.wantStderr) || (tt.wantStderr == "" && stderr.Len() != 0) {
				t.Errorf("stderr = %q, want prefix %q", stderr.String(), tt.wantStderr)
			}
			body, err := os.ReadFile(bodyFile)
			if tt.wantBody == nil {
				if !os.IsNotExist(err) {
					t.Errorf("本文を書いた: %q, %v", body, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tt.wantBody {
				if !strings.Contains(string(body), want) {
					t.Errorf("本文に %q が無い:\n%s", want, body)
				}
			}
		})
	}
}

func TestRunRounds(t *testing.T) {
	dir := t.TempDir()
	reviews := filepath.Join(dir, "reviews.json")
	bot := `{"user":{"login":"github-actions[bot]"},"body":"<!-- claude-review -->x"}`
	if err := os.WriteFile(reviews, []byte("[["+bot+","+bot+"]]"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name       string
		env        map[string]string
		wantCode   int
		wantOutput string
		wantStderr string
	}{
		{
			name:       "上限の前なら proceed=true を足す",
			env:        map[string]string{"MAX_ROUNDS": "3", "RUN_ATTEMPT": "1", "REVIEWS_FILE": reviews},
			wantOutput: "before\nproceed=true\nlimit-reason=\nskip-reason=\n",
		},
		{
			name:       "上限に達したら理由を出し、0 で終える",
			env:        map[string]string{"MAX_ROUNDS": "2", "RUN_ATTEMPT": "1", "REVIEWS_FILE": reviews},
			wantOutput: "before\nproceed=false\nlimit-reason=レビューの回数が上限 (2 回) に達しているので、Claude を呼ばなかった\nskip-reason=\n",
		},
		{
			name:       "REVIEWS_FILE が空なら、数えられなかった理由を出し、0 で終える",
			env:        map[string]string{"MAX_ROUNDS": "3", "RUN_ATTEMPT": "1"},
			wantOutput: "before\nproceed=false\nlimit-reason=\nskip-reason=レビューの回数を数えられなかった (private のリポジトリでは judge の job に pull-requests: read が要る)\n",
		},
		{
			name:       "run の再実行なら通す",
			env:        map[string]string{"MAX_ROUNDS": "2", "RUN_ATTEMPT": "2", "REVIEWS_FILE": reviews},
			wantOutput: "before\nproceed=true\nlimit-reason=\nskip-reason=\n",
		},
		{
			name:     "REVIEWS_FILE を読めなければ 1 で、proceed を出さない",
			env:      map[string]string{"MAX_ROUNDS": "3", "RUN_ATTEMPT": "1", "REVIEWS_FILE": filepath.Join(dir, "missing.json")},
			wantCode: 1, wantOutput: "before\n", wantStderr: "rounds: ",
		},
		{
			name:     "MAX_ROUNDS が無ければ 2",
			env:      map[string]string{"RUN_ATTEMPT": "1"},
			wantCode: 2, wantOutput: "before\n", wantStderr: "rounds: MAX_ROUNDS is required",
		},
		{
			name:     "MAX_ROUNDS が 1 以上の整数でなければ 2",
			env:      map[string]string{"MAX_ROUNDS": "0", "RUN_ATTEMPT": "1"},
			wantCode: 2, wantOutput: "before\n", wantStderr: "rounds: MAX_ROUNDS must be a positive integer: 0",
		},
		{
			name:     "RUN_ATTEMPT が 1 以上の整数でなければ 2",
			env:      map[string]string{"MAX_ROUNDS": "3", "RUN_ATTEMPT": "x"},
			wantCode: 2, wantOutput: "before\n", wantStderr: "rounds: RUN_ATTEMPT must be a positive integer: x",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output := filepath.Join(dir, "github_output")
			if err := os.WriteFile(output, []byte("before\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			tt.env["GITHUB_OUTPUT"] = output
			var stdout, stderr bytes.Buffer
			code := run([]string{"rounds"}, func(name string) string { return tt.env[name] }, strings.NewReader(""), &stdout, &stderr)
			if code != tt.wantCode || stdout.Len() != 0 {
				t.Errorf("code = %d, want %d (stdout: %q, stderr: %s)", code, tt.wantCode, stdout.String(), stderr.String())
			}
			if !strings.HasPrefix(stderr.String(), tt.wantStderr) || (tt.wantStderr == "" && stderr.Len() != 0) {
				t.Errorf("stderr = %q, want prefix %q", stderr.String(), tt.wantStderr)
			}
			got, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.wantOutput {
				t.Errorf("GITHUB_OUTPUT = %q, want %q", got, tt.wantOutput)
			}
		})
	}
	t.Run("GITHUB_OUTPUT が無ければ 2", func(t *testing.T) {
		env := map[string]string{"MAX_ROUNDS": "3", "RUN_ATTEMPT": "1"}
		var stdout, stderr bytes.Buffer
		if code := run([]string{"rounds"}, func(name string) string { return env[name] }, strings.NewReader(""), &stdout, &stderr); code != 2 {
			t.Errorf("code = %d (stderr: %s)", code, stderr.String())
		}
	})
}

func TestRunPrepare(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	actionDir := filepath.Join(dir, "action")
	if err := os.Mkdir(actionDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"high-risk-paths.txt": "^\\.github/\n", "self-paths.txt": "^actions/\n",
		"prompt.md": "差分は <diff> の中、一覧は <high-risk-paths> の中にある。\n", "schema.json": "{\n  \"type\": \"object\"\n}\n",
	} {
		if err := os.WriteFile(filepath.Join(actionDir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	compare := write("compare.json", `{"files":[{"filename":"README.md"},{"filename":".github/a.yml"},{"filename":"actions/x.sh"},{"filename":"scripts/b.sh"}]}`)
	diff := write("pr.diff", "diff --git a/README.md b/README.md\n+hello\n")
	base := func(edit func(env map[string]string)) map[string]string {
		env := map[string]string{"HAS_CLAUDE_TOKEN": "true", "ACTION_DIR": actionDir, "COMPARE_FILE": compare, "DIFF_FILE": diff}
		edit(env)
		return env
	}
	// GITHUB_OUTPUT を name -> value にする。区切りは CLAUDE_REVIEW_EOF_ と 32 桁の 16 進で、出力ごとに違う
	parse := func(t *testing.T, text string) map[string]string {
		t.Helper()
		out, delims := map[string]string{}, map[string]bool{}
		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		for i := 0; i < len(lines); i++ {
			name, delim, heredoc := strings.Cut(lines[i], "<<")
			if !heredoc {
				key, value, _ := strings.Cut(lines[i], "=")
				out[key] = value
				continue
			}
			if len(delim) != len("CLAUDE_REVIEW_EOF_")+32 || !strings.HasPrefix(delim, "CLAUDE_REVIEW_EOF_") || delims[delim] {
				t.Fatalf("区切り = %q", delim)
			}
			delims[delim] = true
			var value []string
			for i++; lines[i] != delim; i++ {
				value = append(value, lines[i])
			}
			out[name] = strings.Join(value, "\n")
		}
		return out
	}
	runPrepare := func(env map[string]string) (int, string, string) {
		output := filepath.Join(dir, "github_output")
		if err := os.WriteFile(output, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		env["GITHUB_OUTPUT"] = output
		var stdout, stderr bytes.Buffer
		code := run([]string{"prepare"}, func(name string) string { return env[name] }, strings.NewReader(""), &stdout, &stderr)
		got, err := os.ReadFile(output)
		if err != nil {
			t.Fatal(err)
		}
		if stdout.Len() != 0 {
			t.Errorf("stdout = %q", stdout.String())
		}
		return code, string(got), stderr.String()
	}

	t.Run("prompt と schema を出して Claude を呼ばせる", func(t *testing.T) {
		code, text, stderr := runPrepare(base(func(env map[string]string) {
			env["EXTRA_HIGH_RISK_PATHS"], env["REVIEW_INSTRUCTIONS"] = "^scripts/", "固有の指示"
		}))
		if code != 0 {
			t.Fatalf("code = %d (stderr: %s)", code, stderr)
		}
		out := parse(t, text)
		if out["call-claude"] != "true" || out["skip-reason"] != "" || out["forced-paths"] != "actions/x.sh" ||
			out["high-risk-paths"] != ".github/a.yml\nactions/x.sh\nscripts/b.sh" || out["schema"] != `{"type":"object"}` {
			t.Errorf("出力 = %v", out)
		}
		prompt := out["prompt"]
		_, rest, ok := strings.Cut(prompt, "差分は <diff-")
		if !ok || len(rest) < 32 {
			t.Fatalf("prompt = %q", prompt)
		}
		nonce := rest[:32]
		want := "差分は <diff-" + nonce + "> の中、一覧は <high-risk-paths-" + nonce + "> の中にある。\n\n## このリポジトリ固有の指示\n\n固有の指示\n\n" +
			"<high-risk-paths-" + nonce + ">\n.github/a.yml\nactions/x.sh\nscripts/b.sh\n</high-risk-paths-" + nonce + ">\n\n" +
			"<diff-" + nonce + ">\ndiff --git a/README.md b/README.md\n+hello\n</diff-" + nonce + ">"
		if prompt != want {
			t.Errorf("prompt =\n%s\nwant\n%s", prompt, want)
		}

		// 囲いの名前は run ごとに変わり、差分から当てられない
		_, text, _ = runPrepare(base(func(map[string]string) {}))
		if strings.Contains(text, nonce) {
			t.Error("2 回目も同じ乱数を使った")
		}
	})
	t.Run("COMPARE_FILE が空なら、Claude を呼ばない理由を出し、0 で終える", func(t *testing.T) {
		code, text, stderr := runPrepare(base(func(env map[string]string) { env["COMPARE_FILE"], env["DIFF_FILE"] = "", "" }))
		out := parse(t, text)
		if code != 0 || out["call-claude"] != "false" || out["skip-reason"] != "差分のファイル一覧を compare API から取得できなかった" ||
			out["prompt"] != "" || out["schema"] != `{"type":"object"}` {
			t.Errorf("code = %d, 出力 = %v (stderr: %s)", code, out, stderr)
		}
	})
	t.Run("DIFF_FILE が空なら、当たったパスと、Claude を呼ばない理由を出す", func(t *testing.T) {
		code, text, _ := runPrepare(base(func(env map[string]string) { env["DIFF_FILE"] = "" }))
		out := parse(t, text)
		if code != 0 || out["call-claude"] != "false" || out["skip-reason"] != "差分の本文を compare API から取得できなかった" ||
			out["high-risk-paths"] != ".github/a.yml\nactions/x.sh" {
			t.Errorf("code = %d, 出力 = %v", code, out)
		}
	})
	t.Run("HAS_CLAUDE_TOKEN が true でなければ Claude を呼ばない", func(t *testing.T) {
		_, text, _ := runPrepare(base(func(env map[string]string) { env["HAS_CLAUDE_TOKEN"] = "false" }))
		if out := parse(t, text); out["call-claude"] != "false" || !strings.Contains(out["skip-reason"], "CLAUDE_CODE_OAUTH_TOKEN") {
			t.Errorf("出力 = %v", out)
		}
	})
	t.Run("MAX_FILES と MAX_DIFF_BYTES を env から読む", func(t *testing.T) {
		_, text, _ := runPrepare(base(func(env map[string]string) { env["MAX_FILES"] = "4" }))
		if out := parse(t, text); out["skip-reason"] != "変更ファイルが 4 件で、compare API の一覧が上限 4 件で切れうる" {
			t.Errorf("出力 = %v", out)
		}
		_, text, _ = runPrepare(base(func(env map[string]string) { env["MAX_DIFF_BYTES"] = "10" }))
		if out := parse(t, text); out["skip-reason"] != "差分が 42 bytes で、上限 10 bytes を超える" {
			t.Errorf("出力 = %v", out)
		}
	})

	failures := []struct {
		name       string
		env        map[string]string
		wantCode   int
		wantStderr string
	}{
		{"壊れたパターンは 1 で、何も出さない", base(func(env map[string]string) { env["EXTRA_HIGH_RISK_PATHS"] = "^plugins/(" }), 1, "prepare: high-risk paths: "},
		{"COMPARE_FILE を読めなければ 1", base(func(env map[string]string) { env["COMPARE_FILE"] = filepath.Join(dir, "missing.json") }), 1, "prepare: "},
		{"DIFF_FILE を読めなければ 1", base(func(env map[string]string) { env["DIFF_FILE"] = filepath.Join(dir, "missing.diff") }), 1, "prepare: "},
		{"ACTION_DIR にファイルが無ければ 1", base(func(env map[string]string) { env["ACTION_DIR"] = dir }), 1, "prepare: "},
		{"HAS_CLAUDE_TOKEN が無ければ 2", base(func(env map[string]string) { delete(env, "HAS_CLAUDE_TOKEN") }), 2, "prepare: HAS_CLAUDE_TOKEN is required"},
		{"ACTION_DIR が無ければ 2", base(func(env map[string]string) { delete(env, "ACTION_DIR") }), 2, "prepare: ACTION_DIR is required"},
		{"MAX_FILES が 1 以上の整数でなければ 2", base(func(env map[string]string) { env["MAX_FILES"] = "0" }), 2, "prepare: MAX_FILES must be a positive integer: 0"},
		{"MAX_DIFF_BYTES が 1 以上の整数でなければ 2", base(func(env map[string]string) { env["MAX_DIFF_BYTES"] = "x" }), 2, "prepare: MAX_DIFF_BYTES must be a positive integer: x"},
	}
	for _, tt := range failures {
		t.Run(tt.name, func(t *testing.T) {
			code, text, stderr := runPrepare(tt.env)
			if code != tt.wantCode || text != "" || !strings.HasPrefix(stderr, tt.wantStderr) {
				t.Errorf("code = %d, 出力 = %q, stderr = %q", code, text, stderr)
			}
		})
	}
}
