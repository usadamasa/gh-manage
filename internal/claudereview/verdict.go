package claudereview

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
)

// リスクとその出どころ。
const (
	RiskLow  = "low"
	RiskHigh = "high"

	SourcePath   = "path"   // 自己変更パスに触れた
	SourceClaude = "claude" // Claude の判定
	SourceLimit  = "limit"  // レビューの回数の上限で Claude を呼ばなかった
	SourceError  = "error"  // Claude のレビューを得られなかった
)

const forcedReason = "claude-review 自身の判定を決めるファイルに触れている"

var (
	aspects    = []string{"correctness", "design", "readability", "testing", "security", "documentation"}
	severities = []string{"must", "should", "nit"}
)

// VerdictInput は、判定に使う値。prepare と Claude の step の結果から作る。
type VerdictInput struct {
	ForcedPaths      string // 自己変更パス (改行区切り)。空でなければ high に固定する
	HighRiskPaths    string // 高リスクパス (改行区切り)。paths に載せるだけ
	LimitReason      string // レビューの回数の上限で止めた理由。空なら止めていない
	SkipReason       string // Claude を呼ばなかった理由
	ClaudeOutcome    string // Claude の step の outcome
	StructuredOutput string // Claude の structured_output
	Execution        []byte // claude-code-action の execution_file の中身。無ければ nil
}

// Finding は、レビューの指摘。
type Finding struct {
	Aspect     string       `json:"aspect"`
	Severity   string       `json:"severity"`
	Path       string       `json:"path"`
	Line       *json.Number `json:"line,omitempty"`
	Problem    string       `json:"problem"`
	Suggestion string       `json:"suggestion"`
}

// Verdict は、レビューとリスクをまとめた判定。claude-review-post の入力になる。
type Verdict struct {
	Risk        string       `json:"risk"`
	Source      string       `json:"source"`
	RiskReason  string       `json:"risk_reason"`
	ClaudeRisk  *string      `json:"claude_risk"`
	Summary     string       `json:"summary"`
	Findings    []Finding    `json:"findings"`
	Paths       []string     `json:"paths"`
	ReviewError string       `json:"review_error"`
	CostUSD     *json.Number `json:"cost_usd"`
	NumTurns    *json.Number `json:"num_turns"`
	DurationMS  *json.Number `json:"duration_ms"`
	Model       *string      `json:"model"`
}

type review struct {
	summary    string
	findings   []Finding
	risk       string
	riskReason string
}

// BuildVerdict は、リスクの既定を high にし、自己変更パスに触れず、検証を通った Claude の low だけを low にする (fail-closed)。
// 自己変更パスに触れても、Claude のレビュー (要約と指摘) は残す。
// 返す error は execution_file を読めなかったことの知らせで、判定は止めない (費用を null にする)。
func BuildVerdict(in VerdictInput) (Verdict, error) {
	rev, reviewError := checkReview(in)

	v := Verdict{
		Findings:    []Finding{},
		Paths:       nonEmptyLines(in.HighRiskPaths),
		ReviewError: reviewError,
	}
	if rev != nil {
		v.ClaudeRisk = &rev.risk
		v.Summary = rev.summary
		v.Findings = rev.findings
	}
	switch {
	case in.LimitReason != "":
		v.Risk, v.Source, v.RiskReason = RiskHigh, SourceLimit, in.LimitReason
	case in.ForcedPaths != "":
		v.Risk, v.Source, v.RiskReason = RiskHigh, SourcePath, forcedReason
	case rev == nil:
		v.Risk, v.Source, v.RiskReason = RiskHigh, SourceError, reviewError
	default:
		v.Risk, v.Source, v.RiskReason = rev.risk, SourceClaude, rev.riskReason
	}

	var usageErr error
	if in.Execution != nil {
		usageErr = v.readUsage(in.Execution)
	}
	return v, usageErr
}

// MarshalVerdict は、判定を 1 行の JSON にする。< > & は escape しない。
func MarshalVerdict(v Verdict) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// checkReview は、Claude のレビューを確かめる。使えないなら nil と理由を返す。
func checkReview(in VerdictInput) (*review, string) {
	switch {
	case in.LimitReason != "":
		return nil, in.LimitReason
	case in.SkipReason != "":
		return nil, in.SkipReason
	case in.ClaudeOutcome != "success":
		outcome := in.ClaudeOutcome
		if outcome == "" {
			outcome = "なし"
		}
		return nil, fmt.Sprintf("Claude の step が成功しなかった (outcome: %s)", outcome)
	case in.StructuredOutput == "":
		return nil, "Claude の structured_output が空"
	}
	value, err := decodeJSON([]byte(in.StructuredOutput))
	if err != nil {
		return nil, fmt.Sprintf("Claude の structured_output が JSON として読めない: %v", err)
	}
	rev, ok := parseReview(value)
	if !ok {
		return nil, "Claude の structured_output が schema に合わない"
	}
	return rev, ""
}

// parseReview は、schema.json と同じ制約を確かめる。Claude Code の schema 検証に頼り切らない。
func parseReview(value any) (*review, bool) {
	obj, ok := value.(map[string]any)
	if !ok || !onlyKeys(obj, "summary", "findings", "risk", "risk_reason") {
		return nil, false
	}
	summary, okSummary := nonEmptyString(obj["summary"])
	risk, okRisk := obj["risk"].(string)
	riskReason, okReason := nonEmptyString(obj["risk_reason"])
	items, okFindings := obj["findings"].([]any)
	if !okSummary || !okRisk || !okReason || !okFindings || (risk != RiskLow && risk != RiskHigh) {
		return nil, false
	}
	findings := make([]Finding, 0, len(items))
	for _, item := range items {
		finding, ok := parseFinding(item)
		if !ok {
			return nil, false
		}
		findings = append(findings, finding)
	}
	return &review{summary: summary, findings: findings, risk: risk, riskReason: riskReason}, true
}

func parseFinding(value any) (Finding, bool) {
	obj, ok := value.(map[string]any)
	if !ok || !onlyKeys(obj, "aspect", "severity", "path", "line", "problem", "suggestion") {
		return Finding{}, false
	}
	aspect, _ := obj["aspect"].(string)
	severity, _ := obj["severity"].(string)
	path, okPath := nonEmptyString(obj["path"])
	problem, okProblem := nonEmptyString(obj["problem"])
	suggestion, okSuggestion := nonEmptyString(obj["suggestion"])
	if !slices.Contains(aspects, aspect) || !slices.Contains(severities, severity) || !okPath || !okProblem || !okSuggestion {
		return Finding{}, false
	}
	finding := Finding{Aspect: aspect, Severity: severity, Path: path, Problem: problem, Suggestion: suggestion}
	if line, has := obj["line"]; has {
		number, ok := line.(json.Number)
		if !ok || !isLineNumber(number) {
			return Finding{}, false
		}
		finding.Line = &number
	}
	return finding, true
}

// isLineNumber は、1 以上の整数かを見る (3.0 や 1e2 のように書いた整数も通す)。
func isLineNumber(number json.Number) bool {
	f, err := number.Float64()
	return err == nil && f >= 1 && f == math.Trunc(f)
}

// readUsage は、execution_file (SDK のメッセージの配列) の最後の result と最初の init から、費用・ターン数・時間・モデルを取る。
// Claude が失敗しても費用はかかるので取る。読めないときは null のままにして error を返す。
func (v *Verdict) readUsage(execution []byte) error {
	value, err := decodeJSON(execution)
	if err != nil {
		return fmt.Errorf("failed to read the execution file, record the cost as null: %w", err)
	}
	messages, ok := value.([]any)
	if !ok {
		return errors.New("failed to read the execution file, record the cost as null: not an array")
	}
	var result, init map[string]any
	for _, message := range messages {
		obj, ok := message.(map[string]any)
		if !ok {
			continue
		}
		switch {
		case obj["type"] == "result":
			result = obj
		case obj["type"] == "system" && obj["subtype"] == "init" && init == nil:
			init = obj
		}
	}
	v.CostUSD = numberOrNil(result["total_cost_usd"])
	v.NumTurns = numberOrNil(result["num_turns"])
	v.DurationMS = numberOrNil(result["duration_ms"])
	if model, ok := init["model"].(string); ok {
		v.Model = &model
	}
	return nil
}

// decodeJSON は、JSON の値を 1 つだけ読む。数値は書かれたとおりに残す。値の後に続きがあればエラーにする。
func decodeJSON(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected data after the JSON value")
	}
	return value, nil
}

func onlyKeys(obj map[string]any, allowed ...string) bool {
	for key := range obj {
		if !slices.Contains(allowed, key) {
			return false
		}
	}
	return true
}

func nonEmptyString(value any) (string, bool) {
	s, ok := value.(string)
	return s, ok && s != ""
}

func numberOrNil(value any) *json.Number {
	if number, ok := value.(json.Number); ok {
		return &number
	}
	return nil
}

func nonEmptyLines(text string) []string {
	lines := []string{}
	for _, line := range strings.Split(text, "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
