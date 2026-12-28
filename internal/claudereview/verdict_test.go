package claudereview

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const (
	reviewLow  = `{"summary":"README の誤字を直す変更","findings":[{"aspect":"documentation","severity":"nit","path":"README.md","line":3,"problem":"誤字が残る","suggestion":"表記を直す"}],"risk":"low","risk_reason":"文書だけの変更"}`
	execution  = `[{"type":"system","subtype":"init","model":"claude-test-model"},{"type":"assistant","message":{"content":[]}},{"type":"result","subtype":"success","total_cost_usd":0.1234,"num_turns":7,"duration_ms":45678}]`
	selfPath   = ".github/workflows/claude-review.yaml"
	docsReason = "文書だけの変更"
)

// reviewLow の一部を書き換えた structured_output
func reviewWith(t *testing.T, edit func(review map[string]any)) string {
	t.Helper()
	var review map[string]any
	if err := json.Unmarshal([]byte(reviewLow), &review); err != nil {
		t.Fatal(err)
	}
	edit(review)
	data, err := json.Marshal(review)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func firstFinding(review map[string]any) map[string]any {
	return review["findings"].([]any)[0].(map[string]any)
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestBuildVerdict(t *testing.T) {
	reviewHigh := strings.Replace(reviewLow, `"risk":"low"`, `"risk":"high"`, 1)
	tests := []struct {
		name            string
		in              VerdictInput
		wantRisk        string
		wantSource      string
		wantReason      string // 空なら見ない
		wantClaudeRisk  any
		wantFindings    int
		wantPaths       []string
		wantReviewError bool
	}{
		{
			name:       "検証を通った low は low、source は claude で、レビューを残す",
			in:         VerdictInput{ClaudeOutcome: "success", StructuredOutput: reviewLow},
			wantRisk:   RiskLow,
			wantSource: SourceClaude, wantReason: docsReason, wantClaudeRisk: "low", wantFindings: 1,
		},
		{
			name:       "Claude の high は high、source は claude",
			in:         VerdictInput{ClaudeOutcome: "success", StructuredOutput: reviewHigh},
			wantRisk:   RiskHigh,
			wantSource: SourceClaude, wantClaudeRisk: "high", wantFindings: 1,
		},
		{
			name: "高リスクパスに触れても Claude の low は low、source は claude で、当たったパスを残す",
			in: VerdictInput{
				ClaudeOutcome: "success", StructuredOutput: reviewLow, HighRiskPaths: ".github/a.yml\n.claude/hooks/b.sh",
			},
			wantRisk: RiskLow, wantSource: SourceClaude, wantReason: docsReason, wantClaudeRisk: "low", wantFindings: 1,
			wantPaths: []string{".github/a.yml", ".claude/hooks/b.sh"},
		},
		{
			name:     "高リスクパスに触れて Claude が失敗したら high、source は error",
			in:       VerdictInput{ClaudeOutcome: "failure", HighRiskPaths: ".github/a.yml"},
			wantRisk: RiskHigh, wantSource: SourceError, wantPaths: []string{".github/a.yml"}, wantReviewError: true,
		},
		{
			name: "自己変更パスに触れたら Claude の low でも high、source は path で、レビューは残す",
			in: VerdictInput{
				ClaudeOutcome: "success", StructuredOutput: reviewLow,
				ForcedPaths: selfPath, HighRiskPaths: selfPath + "\nflake.lock",
			},
			wantRisk: RiskHigh, wantSource: SourcePath, wantReason: forcedReason, wantClaudeRisk: "low", wantFindings: 1,
			wantPaths: []string{selfPath, "flake.lock"},
		},
		{
			name:     "自己変更パスに触れて Claude も失敗したら high、source は path、review_error を残す",
			in:       VerdictInput{ClaudeOutcome: "failure", ForcedPaths: "actions/claude-review/prompt.md"},
			wantRisk: RiskHigh, wantSource: SourcePath, wantReviewError: true,
		},
		{
			name:     "skip の理由があれば high、source は error",
			in:       VerdictInput{ClaudeOutcome: "skipped", SkipReason: "no token"},
			wantRisk: RiskHigh, wantSource: SourceError, wantReason: "no token", wantReviewError: true,
		},
		{
			name:     "Claude の step が失敗したら、レビューが読めても high、source は error",
			in:       VerdictInput{ClaudeOutcome: "failure", StructuredOutput: reviewLow},
			wantRisk: RiskHigh, wantSource: SourceError, wantReviewError: true,
		},
		{
			name:     "上限で止めたら high、source は limit",
			in:       VerdictInput{ClaudeOutcome: "skipped", LimitReason: "上限に達した"},
			wantRisk: RiskHigh, wantSource: SourceLimit, wantReason: "上限に達した", wantReviewError: true,
		},
		{
			name: "上限は、自己変更パスと読めたレビューより先に効く",
			in: VerdictInput{
				ClaudeOutcome: "success", StructuredOutput: reviewLow, LimitReason: "上限に達した", ForcedPaths: selfPath,
			},
			wantRisk: RiskHigh, wantSource: SourceLimit, wantReason: "上限に達した", wantReviewError: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := BuildVerdict(tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if got.Risk != tt.wantRisk || got.Source != tt.wantSource {
				t.Errorf("risk, source = %s, %s, want %s, %s", got.Risk, got.Source, tt.wantRisk, tt.wantSource)
			}
			if tt.wantReason != "" && got.RiskReason != tt.wantReason {
				t.Errorf("risk_reason = %q, want %q", got.RiskReason, tt.wantReason)
			}
			if claudeRisk := deref(got.ClaudeRisk); claudeRisk != tt.wantClaudeRisk {
				t.Errorf("claude_risk = %v, want %v", claudeRisk, tt.wantClaudeRisk)
			}
			if len(got.Findings) != tt.wantFindings {
				t.Errorf("findings = %d 件, want %d 件", len(got.Findings), tt.wantFindings)
			}
			if !slices.Equal(got.Paths, tt.wantPaths) {
				t.Errorf("paths = %q, want %q", got.Paths, tt.wantPaths)
			}
			if (got.ReviewError != "") != tt.wantReviewError {
				t.Errorf("review_error = %q, want non-empty: %v", got.ReviewError, tt.wantReviewError)
			}
			if tt.wantSource == SourceError && got.RiskReason != got.ReviewError {
				t.Errorf("risk_reason = %q, want the review_error %q", got.RiskReason, got.ReviewError)
			}
		})
	}
}

// schema に合わない structured_output は、どれも high の error になる (Claude の low を通さない)
func TestBuildVerdictRejectsInvalidReview(t *testing.T) {
	tests := []struct {
		name   string
		output string
	}{
		{name: "空", output: ""},
		{name: "JSON として壊れている", output: `{"risk":"low"`},
		{name: "JSON の値の後に続きがある", output: reviewLow + reviewLow},
		{name: "object でない", output: `[` + reviewLow + `]`},
		{name: "risk が enum の外", output: reviewWith(t, func(r map[string]any) { r["risk"] = "LOW" })},
		{name: "summary が無い", output: reviewWith(t, func(r map[string]any) { delete(r, "summary") })},
		{name: "summary が空", output: reviewWith(t, func(r map[string]any) { r["summary"] = "" })},
		{name: "risk_reason が無い", output: reviewWith(t, func(r map[string]any) { delete(r, "risk_reason") })},
		{name: "findings が無い", output: reviewWith(t, func(r map[string]any) { delete(r, "findings") })},
		{name: "知らないキーがある", output: reviewWith(t, func(r map[string]any) { r["extra"] = 1 })},
		{name: "指摘が数値", output: reviewWith(t, func(r map[string]any) { r["findings"] = []any{1} })},
		{name: "指摘の観点が enum の外", output: reviewWith(t, func(r map[string]any) { firstFinding(r)["aspect"] = "style" })},
		{name: "指摘の重さが enum の外", output: reviewWith(t, func(r map[string]any) { firstFinding(r)["severity"] = "info" })},
		{name: "指摘に直し方が無い", output: reviewWith(t, func(r map[string]any) { delete(firstFinding(r), "suggestion") })},
		{name: "指摘の path が空", output: reviewWith(t, func(r map[string]any) { firstFinding(r)["path"] = "" })},
		{name: "指摘に知らないキーがある", output: reviewWith(t, func(r map[string]any) { firstFinding(r)["extra"] = "x" })},
		{name: "指摘の line が 0", output: reviewWith(t, func(r map[string]any) { firstFinding(r)["line"] = 0 })},
		{name: "指摘の line が小数", output: reviewWith(t, func(r map[string]any) { firstFinding(r)["line"] = 1.5 })},
		{name: "指摘の line が文字列", output: reviewWith(t, func(r map[string]any) { firstFinding(r)["line"] = "3" })},
		{name: "指摘の line が null", output: reviewWith(t, func(r map[string]any) { firstFinding(r)["line"] = nil })},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := BuildVerdict(VerdictInput{ClaudeOutcome: "success", StructuredOutput: tt.output})
			if err != nil {
				t.Fatal(err)
			}
			if got.Risk != RiskHigh || got.Source != SourceError || got.ClaudeRisk != nil || got.ReviewError == "" {
				t.Errorf("verdict = %+v, want a high error with a review_error", got)
			}
			if len(got.Findings) != 0 || got.Summary != "" {
				t.Errorf("summary, findings = %q, %v, want empty", got.Summary, got.Findings)
			}
		})
	}
}

func TestBuildVerdictAcceptsOptionalLine(t *testing.T) {
	for _, output := range []string{
		reviewWith(t, func(r map[string]any) { delete(firstFinding(r), "line") }),
		strings.Replace(reviewLow, `"line":3`, `"line":3.0`, 1),
		strings.Replace(reviewLow, `"line":3`, `"line":1e2`, 1),
		reviewWith(t, func(r map[string]any) { r["findings"] = []any{} }),
	} {
		got, err := BuildVerdict(VerdictInput{ClaudeOutcome: "success", StructuredOutput: output})
		if err != nil {
			t.Fatal(err)
		}
		if got.Risk != RiskLow || got.Source != SourceClaude {
			t.Errorf("BuildVerdict(%s) = %s, %s, want low, claude", output, got.Risk, got.Source)
		}
	}
}

func TestBuildVerdictUsage(t *testing.T) {
	tests := []struct {
		name      string
		in        VerdictInput
		wantUsage [4]any // cost_usd, num_turns, duration_ms, model
		wantErr   bool
		wantRisk  string
	}{
		{
			name:      "execution_file の result と init から、費用・ターン数・時間・モデルを取る",
			in:        VerdictInput{ClaudeOutcome: "success", StructuredOutput: reviewLow, Execution: []byte(execution)},
			wantUsage: [4]any{json.Number("0.1234"), json.Number("7"), json.Number("45678"), "claude-test-model"},
			wantRisk:  RiskLow,
		},
		{
			name:      "Claude の step が失敗しても、execution_file があれば費用を取る",
			in:        VerdictInput{ClaudeOutcome: "failure", Execution: []byte(execution)},
			wantUsage: [4]any{json.Number("0.1234"), json.Number("7"), json.Number("45678"), "claude-test-model"},
			wantRisk:  RiskHigh,
		},
		{
			name:     "execution_file が無ければ null",
			in:       VerdictInput{ClaudeOutcome: "skipped", SkipReason: "no token"},
			wantRisk: RiskHigh,
		},
		{
			name:     "execution_file が JSON として読めなくても、null にして判定を出す",
			in:       VerdictInput{ClaudeOutcome: "success", StructuredOutput: reviewLow, Execution: []byte(`[{"type":`)},
			wantErr:  true,
			wantRisk: RiskLow,
		},
		{
			name:     "execution_file が配列でなくても、null にして判定を出す",
			in:       VerdictInput{ClaudeOutcome: "success", StructuredOutput: reviewLow, Execution: []byte(`{"type":"result"}`)},
			wantErr:  true,
			wantRisk: RiskLow,
		},
		{
			name: "result は最後のもの、init は最初のものを使い、型が違う値と object でない要素は null にする",
			in: VerdictInput{ClaudeOutcome: "success", StructuredOutput: reviewLow, Execution: []byte(`[1, "x", null,
				{"type":"system","subtype":"init","model":"first"}, {"type":"system","subtype":"init","model":"second"},
				{"type":"result","total_cost_usd":1,"num_turns":1,"duration_ms":1},
				{"type":"result","total_cost_usd":"2","num_turns":9}]`)},
			wantUsage: [4]any{nil, json.Number("9"), nil, "first"},
			wantRisk:  RiskLow,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := BuildVerdict(tt.in)
			if (err != nil) != tt.wantErr {
				t.Errorf("err = %v, want an error: %v", err, tt.wantErr)
			}
			usage := [4]any{deref(got.CostUSD), deref(got.NumTurns), deref(got.DurationMS), deref(got.Model)}
			if usage != tt.wantUsage {
				t.Errorf("usage = %v, want %v", usage, tt.wantUsage)
			}
			if got.Risk != tt.wantRisk {
				t.Errorf("risk = %s, want %s", got.Risk, tt.wantRisk)
			}
		})
	}
}

// 1 行の JSON は、キーを全て持ち (値が無いものは null か空)、数値を書かれたとおりに残し、< > & を escape しない
func TestMarshalVerdict(t *testing.T) {
	output := strings.Replace(reviewLow, "誤字が残る", "a < b && c > d", 1)
	v, err := BuildVerdict(VerdictInput{
		ClaudeOutcome: "success", StructuredOutput: output, HighRiskPaths: "flake.lock", Execution: []byte(execution),
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := MarshalVerdict(v)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"risk":"low","source":"claude","risk_reason":"文書だけの変更","claude_risk":"low","summary":"README の誤字を直す変更",` +
		`"findings":[{"aspect":"documentation","severity":"nit","path":"README.md","line":3,"problem":"a < b && c > d","suggestion":"表記を直す"}],` +
		`"paths":["flake.lock"],"review_error":"","cost_usd":0.1234,"num_turns":7,"duration_ms":45678,"model":"claude-test-model"}` + "\n"
	if string(got) != want {
		t.Errorf("MarshalVerdict =\n%s\nwant\n%s", got, want)
	}

	v, err = BuildVerdict(VerdictInput{ClaudeOutcome: "failure"})
	if err != nil {
		t.Fatal(err)
	}
	got, err = MarshalVerdict(v)
	if err != nil {
		t.Fatal(err)
	}
	reason := "Claude の step が成功しなかった (outcome: failure)"
	want = fmt.Sprintf(`{"risk":"high","source":"error","risk_reason":%q,"claude_risk":null,"summary":"","findings":[],`+
		`"paths":[],"review_error":%q,"cost_usd":null,"num_turns":null,"duration_ms":null,"model":null}`+"\n", reason, reason)
	if string(got) != want {
		t.Errorf("MarshalVerdict =\n%s\nwant\n%s", got, want)
	}
}

// 128 KiB を超える structured_output でも、指摘を全て残す
func TestBuildVerdictLargeReview(t *testing.T) {
	output := reviewWith(t, func(r map[string]any) {
		finding := firstFinding(r)
		finding["problem"] = strings.Repeat("p", 400)
		findings := make([]any, 400)
		for i := range findings {
			findings[i] = finding
		}
		r["findings"] = findings
	})
	if len(output) <= 131072 {
		t.Fatalf("structured_output is %d bytes, want more than 128 KiB", len(output))
	}
	got, err := BuildVerdict(VerdictInput{ClaudeOutcome: "success", StructuredOutput: output})
	if err != nil {
		t.Fatal(err)
	}
	if got.Source != SourceClaude || len(got.Findings) != 400 {
		t.Errorf("source, findings = %s, %d 件, want claude, 400 件", got.Source, len(got.Findings))
	}
}
