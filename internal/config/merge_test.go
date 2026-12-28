package config

import (
	"testing"

	"go.yaml.in/yaml/v4"
)

func parseNode(t *testing.T, s string) *yaml.Node {
	t.Helper()
	n, err := parseMapping([]byte(s))
	if err != nil {
		t.Fatalf("parseMapping(%q) error = %v", s, err)
	}
	return n
}

func encodeNode(t *testing.T, n *yaml.Node) string {
	t.Helper()
	out, err := Encode(n)
	if err != nil {
		t.Fatalf("Encode() error = %v", err)
	}
	return string(out)
}

func TestMerge(t *testing.T) {
	tests := []struct {
		name    string
		base    string
		overlay string
		want    string
	}{
		{
			name: "overlay が {} なら base がそのまま出る",
			base: `repository:
  has_wiki: false
`,
			overlay: "{}",
			want: `repository:
  has_wiki: false
`,
		},
		{
			name: "overlay が空でも base がそのまま出る",
			base: `repository:
  has_wiki: false
`,
			overlay: "",
			want: `repository:
  has_wiki: false
`,
		},
		{
			name: "map は再帰的に merge する",
			base: `repository:
  has_wiki: false
  visibility: public
`,
			overlay: `repository:
  visibility: private
`,
			want: `repository:
  has_wiki: false
  visibility: private
`,
		},
		{
			name: "null は base のキーを削除する",
			base: `secrets:
  A:
    from_env: A
  B:
    from_env: B
`,
			overlay: `secrets:
  A: null
`,
			want: `secrets:
  B:
    from_env: B
`,
		},
		{
			name: "~ も null として扱う",
			base: `secrets:
  A:
    from_env: A
`,
			overlay: `secrets:
  A: ~
`,
			want: "secrets: {}\n",
		},
		{
			name: "トップレベルの null はセクションごと削除する",
			base: `rulesets:
  main: {}
prune:
  rulesets: true
`,
			overlay: "rulesets: null\n",
			want: `prune:
  rulesets: true
`,
		},
		{
			name: "base に無いキーへの null は何もしない",
			base: `repository:
  has_wiki: false
`,
			overlay: `repository:
  homepage: null
`,
			want: `repository:
  has_wiki: false
`,
		},
		{
			name: "list は丸ごと置き換える",
			base: `rules:
  - type: deletion
  - type: non_fast_forward
`,
			overlay: `rules:
  - type: pull_request
`,
			want: `rules:
  - type: pull_request
`,
		},
		{
			name: "list の中の null は削除でなく値として残す",
			base: `rules:
  - type: deletion
`,
			overlay: `rules:
  - type: code_coverage
    parameters:
      minimum_coverage: null
`,
			want: `rules:
  - type: code_coverage
    parameters:
      minimum_coverage: null
`,
		},
		{
			name: "prune は overlay の値で上書きする",
			base: `prune:
  rulesets: false
  secrets: true
`,
			overlay: `prune:
  rulesets: true
`,
			want: `prune:
  rulesets: true
  secrets: true
`,
		},
		{
			name: "labels は名前をキーに merge し、repo は足す・上書きする・null で外す",
			base: `labels:
  bug:
    color: d73a4a
    description: broken
  epic:
    color: 3e4b9e
  wontfix:
    color: ffffff
`,
			overlay: `labels:
  bug:
    color: ff0000
  wontfix: null
  "area: dev":
    color: 1d76db
`,
			want: `labels:
  bug:
    color: ff0000
    description: broken
  epic:
    color: 3e4b9e
  "area: dev":
    color: 1d76db
`,
		},
		{
			name: "scalar を map で置き換える",
			base: "a: x\n",
			overlay: `a:
  b: 1
`,
			want: `a:
  b: 1
`,
		},
		{
			name: "overlay にだけあるキーは後ろに足し、その中の null は落とす",
			base: "z: 1\n",
			overlay: `a:
  b: null
  c: 1
`,
			want: `z: 1
a:
  c: 1
`,
		},
		{
			name: "base 側の null も落とす",
			base: `a: null
b: 1
`,
			overlay: "{}",
			want:    "b: 1\n",
		},
		{
			name: "scalar の書き方を保つ",
			base: `variables:
  GO_VERSION: 1.10
  MODE: "0755"
`,
			overlay: "{}",
			want: `variables:
  GO_VERSION: 1.10
  MODE: "0755"
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := encodeNode(t, merge(parseNode(t, tt.base), parseNode(t, tt.overlay)))
			if got != tt.want {
				t.Errorf("merge() =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestMerge_DoesNotMutateInputs(t *testing.T) {
	const baseSrc = `repository:
  has_wiki: false
list:
  - a
`
	const overlaySrc = `repository:
  has_wiki: true
`
	base, overlay := parseNode(t, baseSrc), parseNode(t, overlaySrc)

	got := merge(base, overlay)
	got.Content[1].Content[1].Value = "changed"
	got.Content[3].Content[0].Value = "changed"

	if s := encodeNode(t, base); s != baseSrc {
		t.Errorf("base was mutated:\n%s", s)
	}
	if s := encodeNode(t, overlay); s != overlaySrc {
		t.Errorf("overlay was mutated:\n%s", s)
	}
}

func TestParseMapping_NotAMap(t *testing.T) {
	if _, err := parseMapping([]byte("- a\n")); err == nil {
		t.Error("parseMapping() error = nil, want error for a sequence")
	}
}
