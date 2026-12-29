package claudereview

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// claude-code-action は全ての input を JSON にした環境変数 (ALL_INPUTS) も作る。Linux は環境変数 1 つを 128 KiB (131072 bytes)
// までに限るので、prompt 以外の input の分として 8 KiB を空ける
const maxPromptJSONBytes = 122880

// ErrCompare は、compare API の応答の files の要素の形が合わないことを表す。
var ErrCompare = errors.New("unexpected shape of the compare response")

// PrepareInput は、Claude を呼ぶかと、呼ぶときの prompt を決めるのに使う値。
type PrepareInput struct {
	Compare            []byte // compare API の応答 (JSON)
	CompareRead        bool   // Compare を取れたか
	Diff               []byte // compare API の差分の本文
	DiffRead           bool   // Diff を取れたか
	HasClaudeToken     bool   // secret CLAUDE_CODE_OAUTH_TOKEN があるか
	MaxFiles           int    // compare API が返す files の上限
	MaxDiffBytes       int    // 差分の大きさの上限
	HighRiskPatterns   string // high-risk-paths.txt の中身
	SelfPatterns       string // self-paths.txt の中身
	ExtraHighRiskPaths string // 呼び出し側のリポジトリ固有のパターン (改行区切り)
	PromptTemplate     string // prompt.md の中身
	ReviewInstructions string // prompt に足す、リポジトリ固有の指示
	Schema             []byte // schema.json の中身
	Nonce              string // 囲いの名前に付ける乱数。run ごとに変える
	PinsVerified       bool   // PinCommits が返した commit が全て gh-manage の main に入っていると、呼び出し側が確かめた
}

// Prepared は、prepare の出力。Claude を呼べない理由は SkipReason に書く。
type Prepared struct {
	CallClaude    bool
	SkipReason    string
	ForcedPaths   string // 当たった自己変更パス (改行区切り)。触れても Claude のレビューは呼ぶ
	HighRiskPaths string // 当たった高リスクパス (改行区切り)。一覧を prompt に渡して変更の内容を Claude に判定させる
	Prompt        string
	Schema        string // 1 行にした schema
}

// Prepare は、差分のファイル一覧と本文から、Claude を呼ぶかと、呼ぶときの prompt を決める。
// error を返すのは、パターンか schema が壊れているときと、files の要素の形が合わないとき
// (照合を飛ばして low 側へ通さない)。
func Prepare(in PrepareInput) (Prepared, error) {
	var schema bytes.Buffer
	if err := json.Compact(&schema, in.Schema); err != nil {
		return Prepared{}, fmt.Errorf("schema: %w", err)
	}
	out := Prepared{Schema: schema.String()}
	skip := func(reason string) (Prepared, error) {
		out.SkipReason = reason
		return out, nil
	}

	if !in.CompareRead {
		return skip("差分のファイル一覧を compare API から取得できなかった")
	}
	files, ok := compareFiles(in.Compare)
	if !ok {
		return skip("compare API の応答に files の配列が無い")
	}
	names, err := changedPaths(files)
	if err != nil {
		return Prepared{}, err
	}
	// 共通の高リスクパスに、自己変更パスと、呼び出し側のリポジトリ固有のパターンを足して照合する
	highRisk, err := ParsePatterns(in.HighRiskPatterns + in.SelfPatterns + "\n" + in.ExtraHighRiskPaths + "\n")
	if err != nil {
		return Prepared{}, fmt.Errorf("high-risk paths: %w", err)
	}
	self, err := ParsePatterns(in.SelfPatterns)
	if err != nil {
		return Prepared{}, fmt.Errorf("self paths: %w", err)
	}
	out.HighRiskPaths = strings.Join(highRisk.Match(names), "\n")
	// 確かめた gh-manage の固定先だけの差分は、claude-review の workflow の `uses:` を変えていても、自己変更パスで固定しない
	_, pinOnly := PinCommits(in.Diff)
	pinOnly = pinOnly && in.DiffRead && in.PinsVerified
	if !pinOnly {
		out.ForcedPaths = strings.Join(self.Match(names), "\n")
	}

	if len(files) >= in.MaxFiles {
		return skip(fmt.Sprintf("変更ファイルが %d 件で、compare API の一覧が上限 %d 件で切れうる", len(files), in.MaxFiles))
	}
	if !in.DiffRead {
		return skip("差分の本文を compare API から取得できなかった")
	}
	if len(in.Diff) > in.MaxDiffBytes {
		return skip(fmt.Sprintf("差分が %d bytes で、上限 %d bytes を超える", len(in.Diff), in.MaxDiffBytes))
	}
	if !in.HasClaudeToken {
		return skip("secret CLAUDE_CODE_OAUTH_TOKEN が未設定で、Claude を呼べない")
	}

	prompt := buildPrompt(in, out.HighRiskPaths, pinOnly)
	if size := promptJSONBytes(prompt); size > maxPromptJSONBytes {
		return skip(fmt.Sprintf("prompt が JSON にすると %d bytes で、環境変数で渡せる上限 %d bytes を超える (差分は %d bytes)",
			size, maxPromptJSONBytes, len(in.Diff)))
	}
	out.CallClaude, out.Prompt = true, prompt
	return out, nil
}

// compareFiles は、compare API の応答から files の配列を取り出す。
func compareFiles(data []byte) ([]any, bool) {
	value, err := decodeJSON(data)
	if err != nil {
		return nil, false
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}
	files, ok := obj["files"].([]any)
	return files, ok
}

// changedPaths は、変更したファイルのパスを 1 行 1 つで返す。rename 元のパスも含める。
func changedPaths(files []any) (string, error) {
	var names []string
	for _, file := range files {
		// null の要素は、jq と同じに、名前が null のファイルとして読む
		obj, ok := file.(map[string]any)
		if !ok && file != nil {
			return "", fmt.Errorf("%w: an element of files is not an object", ErrCompare)
		}
		names = append(names, jqRaw(obj["filename"]))
		if previous := obj["previous_filename"]; previous != nil && previous != false {
			names = append(names, jqRaw(previous))
		}
	}
	return strings.Join(names, "\n"), nil
}

// buildPrompt は、prompt.md に、リポジトリ固有の指示、当たった高リスクパス、差分を足す。
// 差分と、PR の側が決められるファイル名の一覧は、run ごとに乱数の名前 (128 bit) を付けた <diff-...> と
// <high-risk-paths-...> の要素に入れる。PR の側は名前を当てられないので、要素を閉じて続きを指示として読ませることはできない。
// pinOnly なら、確かめた gh-manage の固定先だけの差分だと伝える節を足す。
func buildPrompt(in PrepareInput, highRiskPaths string, pinOnly bool) string {
	tag, pathsTag := "diff-"+in.Nonce, "high-risk-paths-"+in.Nonce
	prompt := strings.NewReplacer("<diff>", "<"+tag+">", "<high-risk-paths>", "<"+pathsTag+">").Replace(in.PromptTemplate)
	prompt = strings.TrimRight(prompt, "\n")
	if in.ReviewInstructions != "" {
		prompt += "\n\n## このリポジトリ固有の指示\n\n" + in.ReviewInstructions
	}
	if pinOnly {
		prompt += "\n\n" + pinSection
	}
	if highRiskPaths == "" {
		highRiskPaths = "なし"
	}
	// 前の shell の実装と同じに、差分の NUL と末尾の改行は除く
	diff := strings.TrimRight(strings.ReplaceAll(string(in.Diff), "\x00", ""), "\n")
	return prompt + "\n\n<" + pathsTag + ">\n" + highRiskPaths + "\n</" + pathsTag + ">\n\n<" + tag + ">\n" + diff + "\n</" + tag + ">"
}

// promptJSONBytes は、prompt を JSON の文字列にしたときの大きさ (末尾の改行を含む) を返す。
func promptJSONBytes(prompt string) int {
	var b strings.Builder
	jqString(&b, prompt)
	return b.Len() + 1
}

// WriteOutputs は、Prepared を GITHUB_OUTPUT の形で w に書く。
// 複数行の値は、値に現れない区切りで書く。delimiter は呼ぶたびに違う乱数の区切りを返す。
func (p Prepared) WriteOutputs(w io.Writer, delimiter func() string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "call-claude=%t\n", p.CallClaude)
	for _, output := range []struct{ name, value string }{
		{"skip-reason", p.SkipReason}, {"forced-paths", p.ForcedPaths}, {"high-risk-paths", p.HighRiskPaths},
		{"prompt", p.Prompt}, {"schema", p.Schema},
	} {
		delim := delimiter()
		fmt.Fprintf(&b, "%s<<%s\n%s\n%s\n", output.name, delim, output.value, delim)
	}
	_, err := io.WriteString(w, b.String())
	return err
}
