package reconcile

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/usadamasa/gh-manage/internal/config"
)

// fakeGitHub applies actions to an in-memory live state, the way GitHub would.
type fakeGitHub struct {
	live  *config.Settings
	calls []string
}

func (f *fakeGitHub) run(t *testing.T, acts []Action) {
	t.Helper()
	for _, a := range acts {
		switch a.Op {
		case ActCreateRepository:
			f.calls = append(f.calls, "create")
			f.live = &config.Settings{Repository: config.Repository{Visibility: a.Repository.Visibility, Description: a.Repository.Description}}
		case ActUpdateRepository:
			b, _ := json.Marshal(a.Fields)
			f.calls = append(f.calls, "patch "+string(b))
			if err := json.Unmarshal(b, &f.live.Repository); err != nil {
				t.Fatal(err)
			}
		case ActSetTopics:
			f.calls = append(f.calls, "topics "+strings.Join(a.Topics, ","))
			f.live.Topics = a.Topics
		case ActUpsertRuleset:
			f.calls = append(f.calls, "upsert ruleset "+a.Name)
			if f.live.Rulesets == nil {
				f.live.Rulesets = map[string]config.Ruleset{}
			}
			f.live.Rulesets[a.Name] = a.Ruleset
		case ActDeleteRuleset:
			f.calls = append(f.calls, "delete ruleset "+a.Name)
			delete(f.live.Rulesets, a.Name)
		case ActUpsertActionsPolicy:
			f.calls = append(f.calls, "upsert actions_policy "+a.Name)
			if f.live.ActionsPolicies == nil {
				f.live.ActionsPolicies = map[string]config.ActionsPolicy{}
			}
			f.live.ActionsPolicies[a.Name] = a.ActionsPolicy
		case ActDeleteActionsPolicy:
			f.calls = append(f.calls, "delete actions_policy "+a.Name)
			delete(f.live.ActionsPolicies, a.Name)
		case ActUpsertLabel, ActDeleteLabel:
			f.runLabel(a)
		case ActSetDependabotRunner:
			f.calls = append(f.calls, "dependabot_runner "+a.Value)
			f.live.DependabotRunner = a.Value
		case ActUpdateSecurity:
			b, _ := json.Marshal(a.Security)
			f.calls = append(f.calls, "security "+string(b))
			if err := json.Unmarshal(b, &f.live.Security); err != nil {
				t.Fatal(err)
			}
		default:
			f.runValue(a)
		}
	}
}

// runValue applies the variable and secret actions.
func (f *fakeGitHub) runValue(a Action) {
	switch a.Op {
	case ActCreateVariable, ActUpdateVariable:
		f.calls = append(f.calls, string(a.Op)+" "+a.Name+"="+a.Value)
		if f.live.Variables == nil {
			f.live.Variables = config.Variables{}
		}
		f.live.Variables[a.Name] = config.Variable{Value: a.Value}
	case ActDeleteVariable:
		f.calls = append(f.calls, "delete variable "+a.Name)
		delete(f.live.Variables, a.Name)
	case ActPutSecret:
		f.calls = append(f.calls, "put "+a.Kind+" "+a.Name+" from "+a.Secret.FromEnv)
		s := f.secrets(a.Kind)
		if *s == nil {
			*s = config.Secrets{}
		}
		(*s)[a.Name] = config.Secret{FromEnv: a.Name}
	case ActDeleteSecret:
		f.calls = append(f.calls, "delete "+a.Kind+" "+a.Name)
		delete(*f.secrets(a.Kind), a.Name)
	}
}

func (f *fakeGitHub) runLabel(a Action) {
	if a.Op == ActDeleteLabel {
		f.calls = append(f.calls, "delete label "+a.Name)
		delete(f.live.Labels, a.Name)
		return
	}
	f.calls = append(f.calls, "upsert label "+a.Name+" "+a.Label.Color+" "+a.Label.Description)
	if f.live.Labels == nil {
		f.live.Labels = map[string]config.Label{}
	}
	f.live.Labels[a.Name] = a.Label
}

func (f *fakeGitHub) secrets(kind string) *config.Secrets {
	if kind == KindDependabotSecret {
		return &f.live.DependabotSecrets
	}
	return &f.live.Secrets
}

func actions(t *testing.T, p RepoPlan, desired *config.Settings) []Action {
	t.Helper()
	acts, err := Actions(p, desired)
	if err != nil {
		t.Fatalf("Actions() error = %v", err)
	}
	return acts
}

// TestApply_Converges applies every golden plan and checks that planning again finds nothing.
func TestApply_Converges(t *testing.T) {
	cases := []string{
		"repository", "rulesets", "prune", "topics", "create_repo", "no_change", "values",
		"managed_topic", "managed_topic_declared", "create_managed", "labels", "labels_prune", "labels_undeclared",
		"actions_policies", "actions_policies_prune", "security", "security_codeql_unavailable", "create_security",
		"dependabot_runner", "dependabot_runner_undeclared", "create_dependabot_runner",
	}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join("testdata/plan", name)
			desired := readSettings(t, filepath.Join(dir, "desired.yaml"))
			w := &fakeGitHub{live: readSettings(t, filepath.Join(dir, "live.yaml"))}
			w.run(t, actions(t, Plan(name, desired, w.live), desired))
			if rest := Plan(name, desired, w.live).Changes; len(rest) != 0 {
				t.Errorf("plan after apply = %+v, want none (calls %q)", rest, w.calls)
			}
		})
	}
}

func TestActions_Calls(t *testing.T) {
	policy := config.ActionsPolicy{
		Enforcement: "active",
		Conditions:  &config.ActionsPolicyConditions{WorkflowPath: &config.WorkflowPath{Include: []string{".github/workflows/a.yml"}, Exclude: []string{}}},
		Rules:       []config.Rule{{Type: "restrict_action_events", Parameters: map[string]any{"allowed_events": []any{"pull_request_target"}}}},
	}
	desired := &config.Settings{
		Repository:      config.Repository{HasWiki: new(false), Visibility: new("public")},
		Rulesets:        map[string]config.Ruleset{"main": {Target: "branch", Enforcement: "active"}},
		ActionsPolicies: map[string]config.ActionsPolicy{"prt": policy},
	}
	tests := []struct {
		name string
		live *config.Settings
		want []string
	}{
		{
			name: "変わったキーだけ PATCH し、ruleset と actions_policy は名前ごとに 1 回",
			live: &config.Settings{
				Repository:      config.Repository{HasWiki: new(true), Visibility: new("public"), HasIssues: new(true)},
				Rulesets:        map[string]config.Ruleset{"main": {Target: "tag", Enforcement: "disabled"}},
				ActionsPolicies: map[string]config.ActionsPolicy{"prt": {Enforcement: "disabled"}},
			},
			want: []string{`patch {"has_wiki":false}`, "upsert ruleset main", "upsert actions_policy prt"},
		},
		{
			name: "無いリポジトリは作ってから宣言した設定を全部入れる",
			live: nil,
			want: []string{"create", `patch {"has_wiki":false,"visibility":"public"}`, "upsert ruleset main", "upsert actions_policy prt"},
		},
		{
			name: "差分が無ければ何も呼ばない",
			live: &config.Settings{
				Repository:      config.Repository{HasWiki: new(false), Visibility: new("public")},
				Rulesets:        map[string]config.Ruleset{"main": {Target: "branch", Enforcement: "active"}},
				ActionsPolicies: map[string]config.ActionsPolicy{"prt": policy},
			},
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &fakeGitHub{live: tt.live}
			w.run(t, actions(t, Plan("r", desired, tt.live), desired))
			if !reflect.DeepEqual(w.calls, tt.want) {
				t.Errorf("calls = %q, want %q", w.calls, tt.want)
			}
		})
	}
}

// TestActions_ManagedTopic checks that the marker topic is written from what plan decided, not from desired.Topics.
func TestActions_ManagedTopic(t *testing.T) {
	tests := []struct {
		name    string
		desired *config.Settings
		live    *config.Settings
		want    []string
	}{
		{
			"topics 未宣言なら live の topics に marker を足す",
			&config.Settings{ManagedTopic: "gh-managed"},
			&config.Settings{Topics: []string{"go"}},
			[]string{"topics gh-managed,go"},
		},
		{
			"topics を宣言していれば宣言と marker の和にする",
			&config.Settings{ManagedTopic: "gh-managed", Topics: []string{"cli"}},
			&config.Settings{Topics: []string{"cli", "old"}},
			[]string{"topics cli,gh-managed"},
		},
		{
			"marker が付いていれば何も書かない",
			&config.Settings{ManagedTopic: "gh-managed"},
			&config.Settings{Topics: []string{"gh-managed", "go"}},
			nil,
		},
		{
			"新規作成でも marker を付ける",
			&config.Settings{ManagedTopic: "gh-managed"},
			nil,
			[]string{"create", "topics gh-managed"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &fakeGitHub{live: tt.live}
			w.run(t, actions(t, Plan("r", tt.desired, tt.live), tt.desired))
			if !reflect.DeepEqual(w.calls, tt.want) {
				t.Errorf("calls = %q, want %q", w.calls, tt.want)
			}
		})
	}
}

func TestActions_Values(t *testing.T) {
	desired := &config.Settings{
		Prune:             config.Prune{Variables: true, Secrets: true},
		Variables:         config.Variables{"NEW": {Value: "1"}, "CHANGED": {Value: "after"}, "SAME": {Value: "x"}},
		Secrets:           config.Secrets{"B": {FromEnv: "ENV_B"}, "A": {FromEnv: "ENV_A"}},
		DependabotSecrets: config.Secrets{"DEP": {FromEnv: "ENV_DEP"}},
	}
	tests := []struct {
		name string
		live *config.Settings
		want []string
	}{
		{
			name: "variable は作成・更新・prune し、secret は宣言したものを全部書き直す",
			live: &config.Settings{
				Variables: config.Variables{"CHANGED": {Value: "before"}, "SAME": {Value: "x"}, "EXTRA": {Value: "y"}},
				Secrets:   config.Secrets{"A": {FromEnv: "A"}, "OLD": {FromEnv: "OLD"}},
			},
			want: []string{
				"update_variable CHANGED=after",
				"create_variable NEW=1",
				"delete variable EXTRA",
				"put secret A from ENV_A",
				"put secret B from ENV_B",
				"delete secret OLD",
				"put dependabot_secret DEP from ENV_DEP",
			},
		},
		{
			name: "差分が無くても secret は書き直す (値の差分は見えないので)",
			live: &config.Settings{
				Variables:         config.Variables{"NEW": {Value: "1"}, "CHANGED": {Value: "after"}, "SAME": {Value: "x"}},
				Secrets:           config.Secrets{"A": {FromEnv: "A"}, "B": {FromEnv: "B"}},
				DependabotSecrets: config.Secrets{"DEP": {FromEnv: "DEP"}},
			},
			want: []string{"put secret A from ENV_A", "put secret B from ENV_B", "put dependabot_secret DEP from ENV_DEP"},
		},
		{
			name: "新規リポジトリには variable と secret も全部入れる",
			live: nil,
			want: []string{
				"create",
				"create_variable CHANGED=after",
				"create_variable NEW=1",
				"create_variable SAME=x",
				"put secret A from ENV_A",
				"put secret B from ENV_B",
				"put dependabot_secret DEP from ENV_DEP",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &fakeGitHub{live: tt.live}
			w.run(t, actions(t, Plan("r", desired, tt.live), desired))
			if !reflect.DeepEqual(w.calls, tt.want) {
				t.Errorf("calls =\n%q\nwant\n%q", w.calls, tt.want)
			}
		})
	}
}

func TestActions_Labels(t *testing.T) {
	desired := &config.Settings{
		Prune: config.Prune{Labels: true},
		Labels: map[string]config.Label{
			"bug":            {Color: "d73a4a", Description: "Something isn't working"},
			"priority: high": {Color: "b60205", Description: "高"},
		},
	}
	tests := []struct {
		name string
		live *config.Settings
		want []string
	}{
		{
			name: "color と description の両方が違っても名前ごとに 1 回で宣言全体を書く",
			live: &config.Settings{Labels: map[string]config.Label{
				"bug":            {Color: "000000", Description: "old"},
				"priority: high": {Color: "B60205", Description: "高"},
				"wontfix":        {Color: "ffffff"},
			}},
			want: []string{"upsert label bug d73a4a Something isn't working", "delete label wontfix"},
		},
		{
			name: "新規リポジトリには宣言したラベルを全部入れる",
			live: nil,
			want: []string{"create", "upsert label bug d73a4a Something isn't working", "upsert label priority: high b60205 高"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &fakeGitHub{live: tt.live}
			w.run(t, actions(t, Plan("r", desired, tt.live), desired))
			if !reflect.DeepEqual(w.calls, tt.want) {
				t.Errorf("calls =\n%q\nwant\n%q", w.calls, tt.want)
			}
		})
	}
}

func TestActions_Security(t *testing.T) {
	desired := &config.Settings{Security: config.Security{
		SecretScanning:     new(true),
		DependabotAlerts:   new(true),
		CodeQLDefaultSetup: new(true),
	}}
	tests := []struct {
		name string
		live *config.Settings
		want []string
	}{
		{
			name: "変わったキーだけを 1 回で書く",
			live: &config.Settings{Security: config.Security{
				SecretScanning: new(true), DependabotAlerts: new(false), CodeQLDefaultSetup: new(false),
			}},
			want: []string{`security {"dependabot_alerts":true,"codeql_default_setup":true}`},
		},
		{
			name: "対象の言語が無ければ CodeQL は書かない",
			live: &config.Settings{Security: config.Security{SecretScanning: new(false), DependabotAlerts: new(true)}},
			want: []string{`security {"secret_scanning":true}`},
		},
		{
			name: "差分が無ければ何も書かない",
			live: &config.Settings{Security: desired.Security},
		},
		{
			name: "新規リポジトリには言語がまだ無いので CodeQL 以外を入れる",
			live: nil,
			want: []string{"create", `security {"secret_scanning":true,"dependabot_alerts":true}`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &fakeGitHub{live: tt.live}
			w.run(t, actions(t, Plan("r", desired, tt.live), desired))
			if !reflect.DeepEqual(w.calls, tt.want) {
				t.Errorf("calls = %q, want %q", w.calls, tt.want)
			}
		})
	}
}

func TestActions_Skip(t *testing.T) {
	if acts := actions(t, Skip("r", "archived"), &config.Settings{}); len(acts) != 0 {
		t.Errorf("Actions() = %+v, want none", acts)
	}
}

func TestCheckPublish(t *testing.T) {
	private := &config.Settings{Repository: config.Repository{Visibility: new("private")}}
	public := &config.Settings{Repository: config.Repository{Visibility: new("public")}}
	tests := []struct {
		name    string
		plans   []RepoPlan
		wantErr bool
	}{
		{"private → public は拒否", []RepoPlan{Plan("a", public, private)}, true},
		{"public → private は通す", []RepoPlan{Plan("a", private, public)}, false},
		{"public で新規作成は通す", []RepoPlan{Plan("a", public, nil)}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckPublish(tt.plans)
			if (err != nil) != tt.wantErr {
				t.Errorf("CheckPublish() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil && !strings.Contains(err.Error(), "a") {
				t.Errorf("error %q should name the repository", err)
			}
		})
	}
}
