package claudereview

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	// ReviewMarker は、レビューの本文の先頭に置き、claude-review が書いたレビューを見分ける。
	ReviewMarker = "<!-- claude-review -->"
	// LimitMarker は、上限の知らせの先頭に置く。ReviewMarker で始まらないので、レビューの回数に入らない。
	LimitMarker = "<!-- claude-review:limit -->"

	noVerdictReason = "レビューの job から結果を受け取れなかった"
	zeroWidthSpace  = "\u200b"
)

// CommentInput は、PR に書くコメントを作るのに使う値。
type CommentInput struct {
	Repo         string // owner/name
	PR           string // PR の番号
	SHA          string // 完全な head SHA
	RunURL       string // run の URL
	Label        string // 起点のラベル
	Verdict      []byte // claude-review verdict の出力。空か形が合わなければ error の high として書く
	Reviews      []byte // GraphQL で読んだ PR のレビューの全ページ (gh api graphql --paginate --slurp の出力)
	ReviewsRead  bool   // Reviews を読めたか。false なら round を数えず、隠す対象も出さない
	MaxRounds    int    // レビューの回数の上限
	MaxBodyChars int    // 本文の文字数の上限 (末尾の改行を含む)
}

// Comment は、PR に書くコメントと、そのあとの書き込みに使う値。
type Comment struct {
	Risk     string   `json:"risk"`
	Source   string   `json:"source"`
	Round    *int     `json:"round"`    // 今回を含めたレビューの番号。数えられなければ null
	Outdated []string `json:"outdated"` // 書いた後に隠す、前のレビューと上限の知らせの node ID
	Body     string   `json:"-"`        // 本文。末尾の改行は含まない
}

// ErrReviews は、読んだレビューの形が GraphQL の応答と合わないことを表す。
var ErrReviews = errors.New("unexpected shape of the reviews")

// 判定のうち、コメントに使う値。
type commentVerdict struct {
	risk, riskReason, summary, reviewError string
	source, claudeRisk                     any
	paths                                  []string
	findings                               []commentFinding
	costUSD, numTurns, durationMS, model   any
}

type commentFinding struct {
	severity, aspect, path, problem, suggestion string
	line                                        *json.Number
}

// 前に書かれたレビュー。
type priorReview struct {
	ID              *string `json:"id"`
	ViewerDidAuthor bool    `json:"viewerDidAuthor"`
	IsMinimized     bool    `json:"isMinimized"`
	Body            *string `json:"body"`
}

// BuildComment は、判定と前のレビューから、PR に書くコメントを作る。
// error を返すのは、ReviewsRead なのに Reviews の形が合わないときだけ。
func BuildComment(in CommentInput) (Comment, error) {
	v, ok := parseCommentVerdict(in.Verdict)
	if !ok {
		v = commentVerdict{risk: RiskHigh, source: SourceError, riskReason: noVerdictReason, reviewError: noVerdictReason}
	}
	out := Comment{Risk: v.risk, Source: jqRaw(v.source), Outdated: []string{}}

	if in.ReviewsRead {
		reviews, err := parsePriorReviews(in.Reviews)
		if err != nil {
			return Comment{}, err
		}
		round, outdated, err := countReviews(reviews, out.Source)
		if err != nil {
			return Comment{}, err
		}
		out.Round, out.Outdated = &round, outdated
	}

	if out.Source == SourceLimit {
		out.Body = limitBody(in, v.riskReason)
		return out, nil
	}
	out.Body = newCommentRenderer(in, v, out.Round).render()
	return out, nil
}

// parseCommentVerdict は、判定の JSON を読む。空か、コメントに使う値の形が合わなければ false を返す。
func parseCommentVerdict(text []byte) (commentVerdict, bool) {
	value, err := decodeJSON([]byte(strings.TrimRight(string(text), "\n")))
	if err != nil {
		return commentVerdict{}, false
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return commentVerdict{}, false
	}
	v := commentVerdict{
		source: obj["source"], claudeRisk: obj["claude_risk"],
		costUSD: obj["cost_usd"], numTurns: obj["num_turns"], durationMS: obj["duration_ms"], model: obj["model"],
	}
	var okRisk, okReason, okSummary, okError bool
	v.risk, okRisk = obj["risk"].(string)
	v.riskReason, okReason = obj["risk_reason"].(string)
	v.summary, okSummary = obj["summary"].(string)
	v.reviewError, okError = obj["review_error"].(string)
	if !okRisk || !okReason || !okSummary || !okError || (v.risk != RiskLow && v.risk != RiskHigh) {
		return commentVerdict{}, false
	}
	if v.paths, ok = stringList(obj["paths"]); !ok {
		return commentVerdict{}, false
	}
	items, ok := obj["findings"].([]any)
	if !ok {
		return commentVerdict{}, false
	}
	for _, item := range items {
		finding, ok := parseCommentFinding(item)
		if !ok {
			return commentVerdict{}, false
		}
		v.findings = append(v.findings, finding)
	}
	return v, true
}

func parseCommentFinding(value any) (commentFinding, bool) {
	obj, ok := value.(map[string]any)
	if !ok {
		return commentFinding{}, false
	}
	var f commentFinding
	texts := []struct {
		key string
		to  *string
	}{{"severity", &f.severity}, {"aspect", &f.aspect}, {"path", &f.path}, {"problem", &f.problem}, {"suggestion", &f.suggestion}}
	for _, text := range texts {
		if *text.to, ok = obj[text.key].(string); !ok {
			return commentFinding{}, false
		}
	}
	if !slices.Contains(severities, f.severity) {
		return commentFinding{}, false
	}
	switch line := obj["line"].(type) {
	case nil:
	case json.Number:
		if !isLineNumber(line) {
			return commentFinding{}, false
		}
		f.line = &line
	default:
		return commentFinding{}, false
	}
	return f, true
}

func stringList(value any) ([]string, bool) {
	items, ok := value.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// parsePriorReviews は、GraphQL の応答の全ページから、レビューを順に取り出す。
func parsePriorReviews(data []byte) ([]priorReview, error) {
	var pages []struct {
		Data struct {
			Repository struct {
				PullRequest struct {
					Reviews struct {
						Nodes *[]priorReview `json:"nodes"`
					} `json:"reviews"`
				} `json:"pullRequest"`
			} `json:"repository"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &pages); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrReviews, err)
	}
	var reviews []priorReview
	for _, page := range pages {
		nodes := page.Data.Repository.PullRequest.Reviews.Nodes
		if nodes == nil {
			return nil, fmt.Errorf("%w: a page has no nodes", ErrReviews)
		}
		reviews = append(reviews, *nodes...)
	}
	return reviews, nil
}

// countReviews は、今回を含めたレビューの番号と、今回を書いた後に隠すレビューの node ID を返す。
// 数えるのは、この token が書き、本文がマーカーで始まるレビュー (隠したものを含む)。
// 隠すのは、まだ隠していない上限の知らせと、今回が上限の知らせでなければ前のレビュー。
func countReviews(reviews []priorReview, source string) (int, []string, error) {
	round := 1
	outdated := []string{}
	for _, review := range reviews {
		if !review.ViewerDidAuthor {
			continue
		}
		if review.Body == nil {
			return 0, nil, fmt.Errorf("%w: a review has no body", ErrReviews)
		}
		isReview := strings.HasPrefix(*review.Body, ReviewMarker)
		if isReview {
			round++
		}
		hide := strings.HasPrefix(*review.Body, LimitMarker) || (source != SourceLimit && isReview)
		if review.IsMinimized || !hide {
			continue
		}
		if review.ID == nil {
			return 0, nil, fmt.Errorf("%w: a review has no id", ErrReviews)
		}
		outdated = append(outdated, *review.ID)
	}
	return round, outdated, nil
}

// limitBody は、上限に達して Claude を呼ばなかったことの知らせ (Markdown) を描く。
// 値はどれも action と呼び出し側の workflow が決めるもので、PR の側の文字列は入らない。
// 隠しコメントにはラベルの名前が入るので、> を除いてコメントを閉じさせない。
func limitBody(in CommentInput, reason string) string {
	instruction := "レビューの回数が上限に達した。ラベル " + in.Label + " を付け直さず、run も再実行せず、残った指摘の扱いを尋ねる。"
	return strings.Join([]string{
		LimitMarker,
		"### claude-review · レビューなし · " + commitLink(in) + " · [run](" + in.RunURL + ")",
		"",
		"> [!CAUTION]",
		"> " + reason + "。この commit はレビューしていないので、risk は high にした。",
		"",
		"前のレビューの指摘はそのまま残してある。追加で 1 回だけ回すなら、人が [run](" + in.RunURL + ") の画面で「Re-run all jobs」を押す。",
		"",
		"<!-- claude-review:agent " + strings.ReplaceAll(instruction, ">", "") + " -->",
	}, "\n")
}

func commitLink(in CommentInput) string {
	return "[`" + runePrefix(in.SHA, 7) + "`](https://github.com/" + in.Repo + "/pull/" + in.PR + "/commits/" + in.SHA + ")"
}

// ---- 文字列の扱い。要約・指摘・パスは PR の側が決められる文字列として扱う ----

// Claude が認証情報に触れた場合に備え、GitHub と Anthropic の token の形をした文字列は伏せる
var tokenPattern = regexp.MustCompile(`gh[opsur]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|sk-ant-[A-Za-z0-9_-]{20,}`)

var newlines = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ")

func redact(s string) string { return tokenPattern.ReplaceAllLiteralString(s, "[redacted]") }

// esc は、人が読む文にする。mention を通知させず、< の後に幅の無い空白を挟んで HTML のタグとコメントを開かせない。
func esc(s string) string {
	s = strings.ReplaceAll(redact(s), "@", "@"+zeroWidthSpace)
	return strings.ReplaceAll(s, "<", "<"+zeroWidthSpace)
}

func oneline(s string) string { return newlines.Replace(s) }

// code は、code span の中身にする。backtick で code span を閉じさせない。
func code(s string) string { return esc(strings.ReplaceAll(s, "`", "'")) }

// cell は、表のセルにする。改行と | で表を崩させない (| は code span の中でも区切りになる)。
func cell(s string) string { return strings.ReplaceAll(oneline(s), "|", `\|`) }

func clip(s string, n int) string {
	if runeLen(s) > n {
		return runePrefix(s, n) + "…"
	}
	return s
}

// linkable は、path を blob へのリンクにしてよいかを返す。
// 空・.・.. の segment と絶対パスは、リンクの先がリポジトリの外へ出うるのでリンクにしない。
// token の形の文字列を含む path も、URL に token を残さないようリンクにしない。
func linkable(path string) bool {
	if strings.HasPrefix(path, "/") || redact(path) != path {
		return false
	}
	for _, segment := range pathSegments(path) {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

// pathSegments は、jq の split("/") と同じに分ける (空の文字列は segment なし)。
func pathSegments(path string) []string {
	if path == "" {
		return nil
	}
	return strings.Split(path, "/")
}

func (f commentFinding) location() string {
	if f.line == nil {
		return f.path
	}
	return f.path + ":" + jqNumber(*f.line)
}

// ---- レビューのコメント ----

// 本文のうち、上限に収めるために切り詰めうる文。
type commentTexts struct {
	summary, riskReason, reviewError string
	paths                            []string
}

func (t commentTexts) mapped(text func(string) string, path func(string) string) commentTexts {
	out := commentTexts{summary: text(t.summary), riskReason: text(t.riskReason), reviewError: text(t.reviewError)}
	out.paths = make([]string, len(t.paths))
	for i, p := range t.paths {
		out.paths[i] = path(p)
	}
	return out
}

// clipped は、最後の手段。文を切り詰め、高リスクパスを先頭の 50 件にする。
func (t commentTexts) clipped() commentTexts {
	t.paths = t.paths[:min(len(t.paths), 50)]
	return t.mapped(func(s string) string { return clip(s, 1000) }, func(s string) string { return clip(s, 200) })
}

type commentRenderer struct {
	in          CommentInput
	v           commentVerdict
	round       *int
	texts       commentTexts // 人が読む部分に使う文
	dataTexts   commentTexts // 隠しブロックに使う文 (token を伏せたもの)
	rows        []string     // 表の行 (重さの順)
	suggestions []string     // Suggestions の行 (番号を除く)
	findingData []string     // 隠しブロックの指摘の JSON
	counts      map[string]int
	instruction string
}

func newCommentRenderer(in CommentInput, v commentVerdict, round *int) *commentRenderer {
	rank := func(f commentFinding) int { return slices.Index(severities, f.severity) }
	slices.SortStableFunc(v.findings, func(a, b commentFinding) int { return rank(a) - rank(b) })
	r := &commentRenderer{in: in, v: v, round: round, counts: map[string]int{}}
	r.texts = commentTexts{summary: v.summary, riskReason: v.riskReason, reviewError: v.reviewError, paths: v.paths}
	r.dataTexts = r.texts.mapped(redact, redact)
	for _, f := range v.findings {
		r.counts[f.severity]++
		r.rows = append(r.rows, r.row(f))
		r.suggestions = append(r.suggestions, "`"+code(oneline(f.location()))+"`: "+esc(oneline(f.suggestion)))
		r.findingData = append(r.findingData, findingData(f))
	}
	r.instruction = r.agentInstruction()
	return r
}

// render は、上限に収まる本文を返す。上限を超えるなら、表と Suggestions の行を減らす。
// それでも超えるなら、隠しブロックの指摘を重さの低い側から落とし、最後に文を切り詰める。
// 本文を書くときに足す末尾の改行の 1 文字を上限から引く。
func (r *commentRenderer) render() string {
	total := len(r.v.findings)
	data := r.data(r.dataTexts, total, false)
	for n := total; n >= 0; n-- {
		if body := r.body(r.texts, n, data); runeLen(body) < r.in.MaxBodyChars {
			return body
		}
	}
	for kept := total - 1; kept >= 0; kept-- {
		if body := r.body(r.texts, 0, r.data(r.dataTexts, kept, false)); runeLen(body) < r.in.MaxBodyChars {
			return body
		}
	}
	return r.body(r.texts.clipped(), 0, r.data(r.dataTexts.clipped(), 0, true))
}

// body は、人が読む部分、JSON を読まなくても分かるエージェント向けの隠しコメント、隠しブロックの順に並べる。
// 隠しコメントの文はこの関数が作るが、ラベルの名前を含むので > を除いてコメントを閉じさせない。
func (r *commentRenderer) body(texts commentTexts, n int, data string) string {
	lines := append(r.human(texts, n),
		"<!-- claude-review:agent "+strings.ReplaceAll(r.instruction, ">", "")+" -->",
		"<!-- claude-review:data", data, "-->")
	return strings.Join(lines, "\n")
}

// human は、人が読む部分を描く。表と Suggestions は先頭の n 件だけを出す。
func (r *commentRenderer) human(texts commentTexts, n int) []string {
	summary := texts.summary
	if texts.reviewError != "" {
		summary = "レビューを得られなかった: " + texts.reviewError
	}
	lines := []string{
		ReviewMarker,
		"### claude-review " + r.badges() + " · " + commitLink(r.in) + " · [run](" + r.in.RunURL + ")",
		"",
		"> [!" + r.alert() + "]",
		"> " + esc(oneline(summary)),
		"",
		"#### Risk: " + r.v.risk,
		"",
		esc(oneline(texts.riskReason)),
		"",
	}
	if len(texts.paths) > 0 {
		lines = append(lines, "<details><summary>High-risk paths ("+strconv.Itoa(len(texts.paths))+")</summary>", "")
		for _, path := range texts.paths {
			lines = append(lines, "- `"+code(oneline(path))+"`")
		}
		lines = append(lines, "", "</details>", "")
	}
	lines = append(lines, "#### Findings", "")
	lines = append(lines, r.findingLines(n)...)
	return append(lines, "")
}

func (r *commentRenderer) findingLines(n int) []string {
	total := len(r.v.findings)
	if total == 0 {
		return []string{"なし"}
	}
	var lines []string
	if n > 0 {
		lines = append(lines, "| Severity | Aspect | Location | Problem |", "| --- | --- | --- | --- |")
		lines = append(lines, r.rows[:n]...)
	}
	if n < total {
		lines = append(lines, "", "本文の上限に収めるため、表と Suggestions から "+strconv.Itoa(total-n)+" 件を省いた。")
	}
	if n > 0 {
		lines = append(lines, "", "<details><summary>Suggestions ("+strconv.Itoa(n)+")</summary>", "")
		for i, suggestion := range r.suggestions[:n] {
			lines = append(lines, strconv.Itoa(i+1)+". "+suggestion)
		}
		lines = append(lines, "", "</details>")
	}
	return lines
}

func (r *commentRenderer) alert() string {
	switch {
	case r.v.risk == RiskHigh || r.counts["must"] > 0 || r.v.reviewError != "":
		return "CAUTION"
	case r.counts["should"] > 0:
		return "WARNING"
	}
	return "NOTE"
}

func (r *commentRenderer) badges() string {
	risk := badge("risk", "high", "da3633", "da3633")
	if r.v.risk == RiskLow {
		risk = badge("risk", "low", "7ee787", "7ee787")
	}
	return strings.Join([]string{
		risk,
		countBadge("must", r.counts["must"], "da3633"),
		countBadge("should", r.counts["should"], "ffc107"),
		countBadge("nit", r.counts["nit"], "80ccff"),
	}, " ")
}

func badge(label, value, light, dark string) string {
	const base = "https://img.shields.io/badge/"
	return `<picture><source media="(prefers-color-scheme: dark)" srcset="` + base + label + "-" + value + "-" + dark +
		`?labelColor=3d444d"><img alt="` + label + ": " + value + `" src="` + base + label + "-" + value + "-" + light + `"></picture>`
}

// countBadge の色は、shields.io が背景の明るさで選ぶ文字色 (#333 か白) とのコントラスト比が 4.5 以上になるものにする。
func countBadge(label string, count int, color string) string {
	if count == 0 {
		return badge(label, "0", "d0d7de", "6e7681")
	}
	return badge(label, strconv.Itoa(count), color, color)
}

func (r *commentRenderer) row(f commentFinding) string {
	severity := f.severity
	if severity == "must" {
		severity = "**must**"
	}
	return "| " + severity + " | " + cell(esc(f.aspect)) + " | " + cell(r.locationMD(f)) + " | " + cell(esc(f.problem)) + " |"
}

// locationMD は、指摘の場所を、レビューした SHA の blob の行へのリンクにする。
func (r *commentRenderer) locationMD(f commentFinding) string {
	text := "`" + code(oneline(f.location())) + "`"
	if !linkable(f.path) {
		return text
	}
	segments := pathSegments(f.path)
	for i, segment := range segments {
		segments[i] = jqURI(segment)
	}
	link := "[" + text + "](https://github.com/" + r.in.Repo + "/blob/" + r.in.SHA + "/" + strings.Join(segments, "/")
	if f.line != nil {
		link += "#L" + jqNumber(*f.line)
	}
	return link + ")"
}

// agentInstruction は、次にエージェントがすることを返す。
// must か should が残り、回数が上限の前なら、直して起点のラベルを付け直させる。
func (r *commentRenderer) agentInstruction() string {
	label := r.in.Label
	switch {
	case r.v.reviewError != "":
		return "レビューを得られなかった。ラベル " + label + " を付け直さず、review_error の理由を報告する。"
	case r.counts["must"]+r.counts["should"] == 0:
		return "回し直しは要らない。"
	case r.round == nil:
		return "レビューの回数を数えられなかった。ラベル " + label + " を付け直さず、残った指摘の扱いを尋ねる。"
	case *r.round < r.in.MaxRounds:
		return "指摘を直して push したら、`gh pr edit " + r.in.PR + " --add-label " + label +
			"` をほかのコマンドとつながずに実行し、レビューを回し直す。"
	}
	return "レビューの回数が上限 (" + strconv.Itoa(r.in.MaxRounds) + " 回) に達した。ラベル " + label +
		" を付け直さず、残った指摘の扱いを尋ねる。"
}

// 隠しブロックの JSON を、key の順を決めて書く。
type dataWriter struct {
	b     strings.Builder
	first bool
}

func (w *dataWriter) key(name string) {
	if !w.first {
		w.b.WriteByte(',')
	}
	w.first = false
	jqString(&w.b, name)
	w.b.WriteByte(':')
}

func (w *dataWriter) text(name, value string) {
	w.key(name)
	jqString(&w.b, value)
}

func (w *dataWriter) raw(name, value string) {
	w.key(name)
	w.b.WriteString(value)
}

func (w *dataWriter) value(name string, value any) {
	w.key(name)
	jqValue(&w.b, value)
}

func findingData(f commentFinding) string {
	w := dataWriter{first: true}
	w.b.WriteByte('{')
	w.text("severity", f.severity)
	w.text("aspect", f.aspect)
	w.text("path", redact(f.path))
	if f.line == nil {
		w.raw("line", "null")
	} else {
		w.raw("line", jqNumber(*f.line))
	}
	w.text("problem", redact(f.problem))
	w.text("suggestion", redact(f.suggestion))
	w.b.WriteByte('}')
	return w.b.String()
}

// data は、隠しブロックの JSON を返す。指摘は先頭の kept 件だけを載せ、落とした件数を omitted_findings に書く。
// 値は token を伏せるだけにし、@ ` < > を \u で書いて JSON として元に戻せる形にする。
// > が無いので、HTML のコメントを閉じる --> と --!> を作れない。
func (r *commentRenderer) data(texts commentTexts, kept int, truncated bool) string {
	w := dataWriter{first: true}
	w.b.WriteByte('{')
	w.raw("version", "1")
	w.text("sha", r.in.SHA)
	w.text("risk", r.v.risk)
	w.value("source", r.v.source)
	w.value("claude_risk", r.v.claudeRisk)
	w.text("risk_reason", texts.riskReason)
	w.text("summary", texts.summary)
	w.raw("findings", "["+strings.Join(r.findingData[:kept], ",")+"]")
	paths := make([]any, len(texts.paths))
	for i, path := range texts.paths {
		paths[i] = path
	}
	w.value("paths", paths)
	w.text("run", r.in.RunURL)
	w.text("review_error", texts.reviewError)
	w.raw("omitted_findings", strconv.Itoa(len(r.v.findings)-kept))
	w.raw("truncated", strconv.FormatBool(truncated))
	if r.round == nil {
		w.raw("round", "null")
	} else {
		w.raw("round", strconv.Itoa(*r.round))
	}
	w.raw("max_rounds", strconv.Itoa(r.in.MaxRounds))
	w.text("agent_instruction", r.instruction)
	// 費用は claude-review verdict が execution_file から取る。前のバージョンの verdict と error の verdict には無い
	w.value("cost_usd", numberOnly(r.v.costUSD))
	w.value("num_turns", numberOnly(r.v.numTurns))
	w.value("duration_ms", numberOnly(r.v.durationMS))
	if model, ok := r.v.model.(string); ok {
		w.text("model", redact(model))
	} else {
		w.raw("model", "null")
	}
	w.b.WriteByte('}')
	return dataEscaper.Replace(w.b.String())
}

var dataEscaper = strings.NewReplacer("@", `\u0040`, "`", `\u0060`, "<", `\u003c`, ">", `\u003e`)

func numberOnly(value any) any {
	if number, ok := value.(json.Number); ok {
		return number
	}
	return nil
}
