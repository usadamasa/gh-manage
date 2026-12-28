package claudereview

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const actionDir = "../../actions/claude-review"

func loadPatterns(t *testing.T, name string) Patterns {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(actionDir, name))
	if err != nil {
		t.Fatal(err)
	}
	patterns, err := ParsePatterns(string(data))
	if err != nil {
		t.Fatal(err)
	}
	return patterns
}

func lines(paths ...string) string {
	return strings.Join(paths, "\n") + "\n"
}

func TestParsePatterns(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int
		wantErr error
	}{
		{name: "コメントと空行は読まない", input: "# a\n\n  # b\n\t\n^x/\n^y/\n", want: 2},
		{name: "末尾に改行が無くても最後の行を読む", input: "^x/\n^y/", want: 2},
		{name: "パターンが 1 つも無ければ ErrNoPattern", input: "# comment only\n\n", wantErr: ErrNoPattern},
		{name: "空のファイルは ErrNoPattern", input: "", wantErr: ErrNoPattern},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePatterns(tt.input)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(got) != tt.want {
				t.Errorf("len = %d, want %d", len(got), tt.want)
			}
		})
	}
}

// 壊れたパターンは照合を飛ばさず、エラーにする (全部を low 側へ通さない)
func TestParsePatternsInvalid(t *testing.T) {
	for _, input := range []string{"^plugins/(", "^ok/\n[a-", `(a)\1`} {
		if _, err := ParsePatterns(input); err == nil || errors.Is(err, ErrNoPattern) {
			t.Errorf("ParsePatterns(%q) err = %v, want a compile error", input, err)
		}
	}
}

func TestMatch(t *testing.T) {
	tests := []struct {
		name     string
		patterns string
		input    string
		want     []string
	}{
		{
			name:     "当たったパスを重複なく byte 順に並べる",
			patterns: "^b/\n^a/\n^Z/",
			input:    lines("b/2", "a/1", "c/3", "b/2", "Z/0", "a/1"),
			want:     []string{"Z/0", "a/1", "b/2"},
		},
		{
			name:     "大文字小文字を区別しない",
			patterns: `^\.claude/`,
			input:    lines(".Claude/settings.json", ".CLAUDE/x", "claude/x"),
			want:     []string{".CLAUDE/x", ".Claude/settings.json"},
		},
		{
			name:     "当たらなければ空",
			patterns: "^a/",
			input:    lines("b/1", "xa/"),
			want:     nil,
		},
		{
			name:     "入力が空なら空",
			patterns: "^a/",
			input:    "",
			want:     nil,
		},
		{
			name:     "末尾に改行が無い最後の行も照合する",
			patterns: "^a/",
			input:    "b/1\na/1",
			want:     []string{"a/1"},
		},
		{
			name:     "パターンは行ごとに独立で、前の行の括弧は次の行に続かない",
			patterns: "^(a|b)/x$\n^c/",
			input:    lines("a/x", "b/x", "c/y", "a/y"),
			want:     []string{"a/x", "b/x", "c/y"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			patterns, err := ParsePatterns(tt.patterns)
			if err != nil {
				t.Fatal(err)
			}
			if got := patterns.Match(tt.input); !slices.Equal(got, tt.want) {
				t.Errorf("Match = %q, want %q", got, tt.want)
			}
		})
	}
}

// 共通の高リスクパス (actions/claude-review/high-risk-paths.txt) の中身を見る
func TestHighRiskPaths(t *testing.T) {
	patterns := loadPatterns(t, "high-risk-paths.txt")
	tests := []struct {
		name  string
		input []string
		want  []string
	}{
		{
			name: "共通の高リスクパスに当たるパスだけを出す",
			input: []string{
				"README.md", ".github/workflows/x.yml", "plugins/dev-workflow/skills/a/SKILL.md",
				"plugins/harness/go.sum", ".claude/settings.json", "internal/cli/root.go", "Taskfile.yml", "flake.lock",
			},
			want: []string{".claude/settings.json", ".github/workflows/x.yml", "Taskfile.yml", "flake.lock", "plugins/harness/go.sum"},
		},
		{
			name:  "接頭辞の付いた textlint の設定 (base.textlintrc.json) も当たる",
			input: []string{".textlintrc.json", "skills/a/base.textlintrc.json", "skills/a/textlintrc.md"},
			want:  []string{".textlintrc.json", "skills/a/base.textlintrc.json"},
		},
		{
			name:  "go-arch-lint の設定は .golangci.yml と同じく当たる",
			input: []string{".go-arch-lint.yml", "sub/.go-arch-lint.yaml", "docs/go-arch-lint.md"},
			want:  []string{".go-arch-lint.yml", "sub/.go-arch-lint.yaml"},
		},
		{
			name: "Claude Code の plugin がコマンドの実行や接続先を決めるファイルは、ルートでも plugins/ の下でも当たる",
			input: []string{
				".claude-plugin/marketplace.json", ".claude-plugin/plugin.json", ".lsp.json", "bin/orm",
				"hooks/hooks.json", "monitors/monitors.json", "plugins/x/.lsp.json", "plugins/x/.mcp.json", "plugins/x/bin/tool",
				"plugins/x/hooks/hooks.json", "plugins/x/monitors/monitors.json", "servers/db.dxt", "servers/db.mcpb",
			},
			want: []string{
				".claude-plugin/marketplace.json", ".claude-plugin/plugin.json", ".lsp.json", "bin/orm",
				"hooks/hooks.json", "monitors/monitors.json", "plugins/x/.lsp.json", "plugins/x/.mcp.json", "plugins/x/bin/tool",
				"plugins/x/hooks/hooks.json", "plugins/x/monitors/monitors.json", "servers/db.dxt", "servers/db.mcpb",
			},
		},
		{
			name: "plugin の設定と名前が似ているだけのパスは当たらない",
			input: []string{
				".claude-plugin/icon.png", "docs/a.lsp.json", "docs/monitors.md", "internal/monitors/monitor.go",
				"sbin/tool", "webhooks/hooks.json", "docs/mcpb.md",
			},
		},
		{
			name:  "置き場がリポジトリごとに違う script と、version だけの変更がある入れ子の plugin.json は含まない",
			input: []string{"scripts/validate.sh", "hooks/register.test.tsx", "plugins/x/.claude-plugin/plugin.json"},
		},
		{
			name: "指示の文章 (CLAUDE.md、AGENTS.md、skill と references の md) は当たらない",
			input: []string{
				"CLAUDE.md", "AGENTS.md", "plugins/x/CLAUDE.md", ".claude/skills/x/SKILL.md",
				".claude/skills/x/references/y.md", "plugins/harness/skills/z/SKILL.md", "plugins/harness/skills/z/references/w.md",
			},
		},
		{
			name:  ".claude/ の下でも実行されるファイルと設定は当たる",
			input: []string{".claude/hooks/a.sh", ".claude/settings.local.json", ".claude/skills/x/run.py", ".mcp.json"},
			want:  []string{".claude/hooks/a.sh", ".claude/settings.local.json", ".claude/skills/x/run.py", ".mcp.json"},
		},
		{
			// macOS の既定のファイルシステムでは .Claude/ も .claude/ として読まれる
			name:  "大文字小文字を区別しない",
			input: []string{".Claude/settings.json", ".GitHub/workflows/x.yml"},
			want:  []string{".Claude/settings.json", ".GitHub/workflows/x.yml"},
		},
		{
			name:  "当たらなければ何も出さない",
			input: []string{"README.md", "plugins/dev-workflow/skills/a/SKILL.md"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := patterns.Match(lines(tt.input...)); !slices.Equal(got, tt.want) {
				t.Errorf("Match = %q, want %q", got, tt.want)
			}
		})
	}
}

// 自己変更パス (actions/claude-review/self-paths.txt) は、判定を決めるファイルと呼び出しの workflow に当たり、
// README・テスト・ほかの action には当たらない
func TestSelfPaths(t *testing.T) {
	patterns := loadPatterns(t, "self-paths.txt")
	want := []string{
		".github/workflows/claude-review.yaml", ".github/workflows/claude-review.yml",
		"actions/claude-review-post/action.yml", "actions/claude-review-post/post.sh", "actions/claude-review-post/render.jq",
		"actions/claude-review/action.yml", "actions/claude-review/high-risk-paths.txt", "actions/claude-review/prepare.sh",
		"actions/claude-review/prompt.md",
		"actions/claude-review/schema.json", "actions/claude-review/self-paths.txt",
	}
	others := []string{
		".github/workflows/ci.yaml", ".github/workflows/claude-review-eval.yaml", "actions/claude-review/README.md",
		"actions/setup-nix/action.yml", "docs/actions/claude-review/prompt.md", "tests/claude-review.bats",
	}
	if got := patterns.Match(lines(append(slices.Clone(want), others...)...)); !slices.Equal(got, want) {
		t.Errorf("Match = %q, want %q", got, want)
	}
}

// 自己変更パスは、actions/claude-review と claude-review-post に今あるファイルを README 以外すべて含む
func TestSelfPathsCoverActionFiles(t *testing.T) {
	patterns := loadPatterns(t, "self-paths.txt")
	root := filepath.Join(actionDir, "..", "..")
	var files []string
	for _, dir := range []string{"actions/claude-review", "actions/claude-review-post"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || d.Name() == "README.md" {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(files)
	if len(files) == 0 {
		t.Fatal("no file found under the action directories")
	}
	if got := patterns.Match(lines(files...)); !slices.Equal(got, files) {
		t.Errorf("Match = %q, want %q", got, files)
	}
}
