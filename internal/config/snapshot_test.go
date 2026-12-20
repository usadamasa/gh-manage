package config

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// overlayHeaderWant is the first line of every overlay that snapshot writes: settings/repos/ から schema を指す。
const overlayHeaderWant = "# yaml-language-server: $schema=../schema.json\n"

func TestEncodeOverlay(t *testing.T) {
	live := baseSettings()
	got, err := EncodeOverlay(live)
	if err != nil {
		t.Fatalf("EncodeOverlay() error = %v", err)
	}
	want := overlayHeaderWant + `repository:
  visibility: public
  has_wiki: false
  delete_branch_on_merge: true
rulesets:
  main:
    target: branch
    enforcement: active
    conditions:
      ref_name:
        include:
          - ~DEFAULT_BRANCH
        exclude: []
    rules:
      - type: deletion
      - type: non_fast_forward
secrets:
  TAGPR_PRIVATE_KEY:
    from_env: TAGPR_PRIVATE_KEY
`
	if string(got) != want {
		t.Errorf("EncodeOverlay() =\n%s\nwant\n%s", got, want)
	}
}

func setBypassActors(s *Settings, actors []BypassActor) {
	rs := s.Rulesets["main"]
	rs.BypassActors = actors
	s.Rulesets["main"] = rs
}

func TestMinimize(t *testing.T) {
	baseNoBypass := strings.Replace(testBase, "    conditions:\n", "    bypass_actors: []\n    conditions:\n", 1)
	tests := []struct {
		name string
		base string
		live func(s *Settings)
		want string
	}{
		{
			name: "base と同じなら {}",
			live: func(*Settings) {},
			want: "{}\n",
		},
		{
			name: "違うフィールドだけ残す",
			live: func(s *Settings) {
				s.Repository.Visibility = new("private")
				s.Repository.Description = new("")
			},
			want: "repository:\n  description: \"\"\n  visibility: private\n",
		},
		{
			name: "live に無い secret は null で消す",
			live: func(s *Settings) { s.Secrets = Secrets{"X": {FromEnv: "X"}} },
			want: "secrets:\n  X:\n    from_env: X\n  TAGPR_PRIVATE_KEY: null\n",
		},
		{
			name: "live に ruleset が無ければセクションごと null",
			live: func(s *Settings) { s.Rulesets = nil },
			want: "rulesets: null\n",
		},
		{
			name: "rules が違えば list 全体を書く",
			live: func(s *Settings) {
				rs := s.Rulesets["main"]
				rs.Rules = []Rule{{Type: "deletion"}}
				s.Rulesets["main"] = rs
			},
			want: "rulesets:\n  main:\n    rules:\n      - type: deletion\n",
		},
		{
			name: "rule の parameters の null は値として残す",
			live: func(s *Settings) {
				rs := s.Rulesets["main"]
				rs.Rules = []Rule{{Type: "code_coverage", Parameters: map[string]any{"minimum_coverage": nil}}}
				s.Rulesets["main"] = rs
			},
			want: "rulesets:\n  main:\n    rules:\n      - type: code_coverage\n        parameters:\n          minimum_coverage: null\n",
		},
		{
			name: "scalar は書き方でなく値で比べる",
			base: testBase + "variables:\n  GO_VERSION: 1.10\n",
			live: func(s *Settings) { s.Variables = Variables{"GO_VERSION": {Value: "1.10"}} },
			want: "{}\n",
		},
		{
			name: "managed_topic は overlay に null で書かず、live の topics からも除く",
			base: testBase + "managed_topic: gh-managed\n",
			live: func(s *Settings) { s.Topics = []string{"gh-managed", "go"} },
			want: "topics:\n  - go\n",
		},
		{
			name: "data は live に無い宣言なので overlay に null で書かない",
			base: testBase + "data:\n  secrets: [OUTSIDE]\n",
			live: func(*Settings) {},
			want: "{}\n",
		},
		{
			name: "live の topics が marker だけなら topics を書かない",
			base: testBase + "managed_topic: gh-managed\n",
			live: func(s *Settings) { s.Topics = []string{"gh-managed"} },
			want: "{}\n",
		},
		{
			name: "base の空の bypass_actors は live も空なら書かない",
			base: baseNoBypass,
			live: func(s *Settings) { setBypassActors(s, []BypassActor{}) },
			want: "{}\n",
		},
		{
			name: "base の空の bypass_actors と違う live の actor は書く",
			base: baseNoBypass,
			live: func(s *Settings) {
				setBypassActors(s, []BypassActor{{ActorID: new(int64(5)), ActorType: "RepositoryRole", BypassMode: "always"}})
			},
			want: "rulesets:\n  main:\n    bypass_actors:\n      - actor_id: 5\n        actor_type: RepositoryRole\n        bypass_mode: always\n",
		},
		{
			name: "base に無い bypass_actors は live が空でも書く",
			live: func(s *Settings) { setBypassActors(s, []BypassActor{}) },
			want: "rulesets:\n  main:\n    bypass_actors: []\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := tt.base
			if base == "" {
				base = testBase
			}
			dir := writeSettings(t, base, nil)
			cfg, err := Load(dir)
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			live := baseSettings()
			if strings.Contains(tt.base, "GO_VERSION") {
				live.Variables = Variables{"GO_VERSION": {Value: "1.10"}}
			}
			tt.live(live)

			got, err := cfg.Minimize(live)
			if err != nil {
				t.Fatalf("Minimize() error = %v", err)
			}
			if want := overlayHeaderWant + tt.want; string(got) != want {
				t.Errorf("Minimize() =\n%s\nwant\n%s", got, want)
			}

			// 書き出した overlay を render すると live に戻る
			if err := os.WriteFile(filepath.Join(dir, "repos", "foo.yaml"), got, 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err = Load(dir)
			if err != nil {
				t.Fatalf("Load() after write error = %v", err)
			}
			rendered, err := cfg.Render("foo")
			if err != nil {
				t.Fatalf("Render() error = %v", err)
			}
			// marker は render でなく plan が足すので、比較からは外す
			normalize(live, cfg.managedTopic)
			normalize(rendered, cfg.managedTopic)
			if !reflect.DeepEqual(rendered, live) {
				t.Errorf("Render(Minimize(live)) =\n%#v\nwant\n%#v", rendered, live)
			}
		})
	}
}

// normalize treats empty and nil collections as the same, as YAML does, and drops the marker topic.
// data は live に無い宣言なので比較から外す。
func normalize(s *Settings, marker string) {
	s.Data = Data{}
	if len(s.Secrets) == 0 {
		s.Secrets = nil
	}
	if len(s.Rulesets) == 0 {
		s.Rulesets = nil
	}
	s.ManagedTopic = ""
	s.Topics = slices.DeleteFunc(slices.Clone(s.Topics), func(t string) bool { return t == marker })
	if len(s.Topics) == 0 {
		s.Topics = nil
	}
}
