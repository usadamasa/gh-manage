package github

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/usadamasa/gh-manage/internal/config"
)

func TestWrites(t *testing.T) {
	rulesetList := fakeResponse{body: `[{"id":7,"name":"main","source_type":"Repository"},{"id":9,"name":"org","source_type":"Organization"}]`}
	tests := []struct {
		name string
		do   func(c *Client) error
		want []string
	}{
		{
			name: "UpdateRepository は渡したキーだけを PATCH する",
			do: func(c *Client) error {
				return c.UpdateRepository(context.Background(), "o", "r", map[string]any{"has_wiki": false})
			},
			want: []string{`PATCH repos/o/r {"has_wiki":false}`},
		},
		{
			name: "CreateRepository は private と description を POST し auto_init する",
			do: func(c *Client) error {
				return c.CreateRepository(context.Background(), "r", config.Repository{Visibility: new("private"), Description: new("d"), HasWiki: new(false)})
			},
			want: []string{`POST user/repos {"auto_init":true,"description":"d","name":"r","private":true}`},
		},
		{
			name: "SetTopics は names を PUT する",
			do:   func(c *Client) error { return c.SetTopics(context.Background(), "o", "r", []string{"go", "cli"}) },
			want: []string{`PUT repos/o/r/topics {"names":["go","cli"]}`},
		},
		{
			name: "SetTopics は空でも空配列を送る",
			do:   func(c *Client) error { return c.SetTopics(context.Background(), "o", "r", nil) },
			want: []string{`PUT repos/o/r/topics {"names":[]}`},
		},
		{
			name: "UpsertRuleset は既存なら PUT",
			do: func(c *Client) error {
				return c.UpsertRuleset(context.Background(), "o", "r", "main", config.Ruleset{Target: "branch", Enforcement: "active", Rules: []config.Rule{{Type: "deletion"}}})
			},
			want: []string{`PUT repos/o/r/rulesets/7 {"enforcement":"active","name":"main","rules":[{"type":"deletion"}],"target":"branch"}`},
		},
		{
			name: "UpsertRuleset は空の bypass_actors を空配列で送る",
			do: func(c *Client) error {
				return c.UpsertRuleset(context.Background(), "o", "r", "main", config.Ruleset{Target: "branch", Enforcement: "active", BypassActors: []config.BypassActor{}})
			},
			want: []string{`PUT repos/o/r/rulesets/7 {"bypass_actors":[],"enforcement":"active","name":"main","target":"branch"}`},
		},
		{
			name: "UpsertRuleset は知らない type とキー、空のリストをそのまま送る",
			do: func(c *Client) error {
				return c.UpsertRuleset(context.Background(), "o", "r", "main", config.Ruleset{Target: "branch", Enforcement: "active", Rules: []config.Rule{
					{Type: "pull_request", Parameters: map[string]any{"brand_new_key": true, "required_reviewers": []any{}}},
				}})
			},
			want: []string{`PUT repos/o/r/rulesets/7 {"enforcement":"active","name":"main","rules":[{"parameters":{"brand_new_key":true,"required_reviewers":[]},"type":"pull_request"}],"target":"branch"}`},
		},
		{
			// GET は値の無いキーを null で返すが、PUT は null を 422 で拒む (code_coverage の max_coverage_drop など)
			name: "UpsertRuleset は parameters の null のキーを送らない",
			do: func(c *Client) error {
				return c.UpsertRuleset(context.Background(), "o", "r", "main", config.Ruleset{Target: "branch", Enforcement: "active", Rules: []config.Rule{
					{Type: "code_coverage", Parameters: map[string]any{"max_coverage_drop": nil, "minimum_coverage": 80}},
					{Type: "brand_new_rule", Parameters: map[string]any{"max_coverage_drop": nil}},
				}})
			},
			want: []string{`PUT repos/o/r/rulesets/7 {"enforcement":"active","name":"main","rules":[{"parameters":{"minimum_coverage":80},"type":"code_coverage"},{"type":"brand_new_rule"}],"target":"branch"}`},
		},
		{
			name: "UpdateRepository は空文字列を送る",
			do: func(c *Client) error {
				return c.UpdateRepository(context.Background(), "o", "r", map[string]any{"description": ""})
			},
			want: []string{`PATCH repos/o/r {"description":""}`},
		},
		{
			name: "UpsertLabel は既存の説明を空にできる",
			do: func(c *Client) error {
				return c.UpsertLabel(context.Background(), "o", "r", "priority: high", config.Label{Color: "b60205"})
			},
			want: []string{`PATCH repos/o/r/labels/priority: high {"color":"b60205","description":""}`},
		},
		{
			name: "UpsertRuleset は無ければ POST (organization の同名は見ない)",
			do: func(c *Client) error {
				return c.UpsertRuleset(context.Background(), "o", "r", "org", config.Ruleset{Target: "tag", Enforcement: "active"})
			},
			want: []string{`POST repos/o/r/rulesets {"enforcement":"active","name":"org","target":"tag"}`},
		},
		{
			name: "DeleteRuleset は名前から id を引いて DELETE",
			do:   func(c *Client) error { return c.DeleteRuleset(context.Background(), "o", "r", "main") },
			want: []string{`DELETE repos/o/r/rulesets/7`},
		},
		{
			name: "UpsertActionsPolicy は既存なら PUT",
			do: func(c *Client) error {
				return c.UpsertActionsPolicy(context.Background(), "o", "r", "prt", config.ActionsPolicy{
					Enforcement: "active",
					Conditions:  &config.ActionsPolicyConditions{WorkflowPath: &config.WorkflowPath{Include: []string{"a.yml"}, Exclude: []string{}}},
					Rules:       []config.Rule{{Type: "restrict_action_events", Parameters: map[string]any{"allowed_events": []string{"pull_request_target"}}}},
				})
			},
			want: []string{`PUT repos/o/r/actions/policies/3 {"conditions":{"workflow_path":{"exclude":[],"include":["a.yml"]}},"enforcement":"active","name":"prt","rules":[{"parameters":{"allowed_events":["pull_request_target"]},"type":"restrict_action_events"}]}`},
		},
		{
			name: "UpsertActionsPolicy は無ければ POST (enterprise の同名は見ない)",
			do: func(c *Client) error {
				return c.UpsertActionsPolicy(context.Background(), "o", "r", "ent", config.ActionsPolicy{Enforcement: "disabled"})
			},
			want: []string{`POST repos/o/r/actions/policies {"enforcement":"disabled","name":"ent"}`},
		},
		{
			name: "DeleteActionsPolicy は名前から id を引いて DELETE",
			do:   func(c *Client) error { return c.DeleteActionsPolicy(context.Background(), "o", "r", "prt") },
			want: []string{`DELETE repos/o/r/actions/policies/3`},
		},
		{
			name: "CreateVariable は POST",
			do:   func(c *Client) error { return c.CreateVariable(context.Background(), "o", "r", "GO", "1.27") },
			want: []string{`POST repos/o/r/actions/variables {"name":"GO","value":"1.27"}`},
		},
		{
			name: "UpdateVariable は名前の URL に PATCH",
			do:   func(c *Client) error { return c.UpdateVariable(context.Background(), "o", "r", "GO", "1.27") },
			want: []string{`PATCH repos/o/r/actions/variables/GO {"name":"GO","value":"1.27"}`},
		},
		{
			name: "DeleteVariable は DELETE",
			do:   func(c *Client) error { return c.DeleteVariable(context.Background(), "o", "r", "GO") },
			want: []string{`DELETE repos/o/r/actions/variables/GO`},
		},
		{
			name: "UpsertLabel は既存なら名前の URL に PATCH",
			do: func(c *Client) error {
				return c.UpsertLabel(context.Background(), "o", "r", "priority: high", config.Label{Color: "b60205", Description: "高"})
			},
			want: []string{`PATCH repos/o/r/labels/priority: high {"color":"b60205","description":"高"}`},
		},
		{
			name: "UpsertLabel は無ければ POST",
			do: func(c *Client) error {
				return c.UpsertLabel(context.Background(), "o", "r", "new", config.Label{Color: "000000"})
			},
			want: []string{`POST repos/o/r/labels {"color":"000000","description":"","name":"new"}`},
		},
		{
			name: "DeleteLabel は名前の URL に DELETE",
			do:   func(c *Client) error { return c.DeleteLabel(context.Background(), "o", "r", "priority: high") },
			want: []string{`DELETE repos/o/r/labels/priority: high`},
		},
		{
			name: "DeleteSecret は actions の secret を DELETE",
			do:   func(c *Client) error { return c.DeleteSecret(context.Background(), "o", "r", SecretsActions, "TOKEN") },
			want: []string{`DELETE repos/o/r/actions/secrets/TOKEN`},
		},
		{
			name: "DeleteSecret は dependabot の secret を DELETE",
			do:   func(c *Client) error { return c.DeleteSecret(context.Background(), "o", "r", SecretsDependabot, "NPM") },
			want: []string{`DELETE repos/o/r/dependabot/secrets/NPM`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, ft := newTestClient(t, map[string]fakeResponse{
				"GET repos/o/r/rulesets?per_page=100": rulesetList,
				"PATCH repos/o/r":                     {body: `{}`},
				"POST user/repos":                     {status: http.StatusCreated, body: `{}`},
				"PUT repos/o/r/topics":                {body: `{}`},
				"PUT repos/o/r/rulesets/7":            {body: `{}`},
				"POST repos/o/r/rulesets":             {status: http.StatusCreated, body: `{}`},
				"DELETE repos/o/r/rulesets/7":         {status: http.StatusNoContent},
				"GET repos/o/r/actions/policies?per_page=100": {
					body: `{"total_count":2,"policies":[{"id":3,"name":"prt","source_type":"Repository"},{"id":5,"name":"ent","source_type":"Enterprise"}]}`,
				},
				"PUT repos/o/r/actions/policies/3":        {body: `{}`},
				"POST repos/o/r/actions/policies":         {status: http.StatusCreated, body: `{}`},
				"DELETE repos/o/r/actions/policies/3":     {status: http.StatusNoContent},
				"POST repos/o/r/actions/variables":        {status: http.StatusCreated, body: `{}`},
				"PATCH repos/o/r/actions/variables/GO":    {status: http.StatusNoContent},
				"DELETE repos/o/r/actions/variables/GO":   {status: http.StatusNoContent},
				"DELETE repos/o/r/actions/secrets/TOKEN":  {status: http.StatusNoContent},
				"DELETE repos/o/r/dependabot/secrets/NPM": {status: http.StatusNoContent},
				"GET repos/o/r/labels?per_page=100":       {body: `[{"name":"priority: high","color":"fbca04"}]`},
				"PATCH repos/o/r/labels/priority: high":   {body: `{}`},
				"POST repos/o/r/labels":                   {status: http.StatusCreated, body: `{}`},
				"DELETE repos/o/r/labels/priority: high":  {status: http.StatusNoContent},
			})
			if err := tt.do(c); err != nil {
				t.Fatalf("error = %v", err)
			}
			if !reflect.DeepEqual(ft.calls, tt.want) {
				t.Errorf("calls =\n%q\nwant\n%q", ft.calls, tt.want)
			}
		})
	}
}

// TestLabelPath_Escaped checks that a label name with a space, a colon or a slash stays one path segment.
func TestLabelPath_Escaped(t *testing.T) {
	c, ft := newTestClient(t, map[string]fakeResponse{"DELETE repos/o/r/labels/area: a/b": {status: http.StatusNoContent}})
	if err := c.DeleteLabel(context.Background(), "o", "r", "area: a/b"); err != nil {
		t.Fatalf("DeleteLabel() error = %v", err)
	}
	if got, want := ft.requests[0].URL.EscapedPath(), "/repos/o/r/labels/area:%20a%2Fb"; got != want {
		t.Errorf("path = %q, want %q", got, want)
	}
}

// TestUpsertRuleset_KeepsDesired checks that dropping null parameters leaves the caller's ruleset as it was.
func TestUpsertRuleset_KeepsDesired(t *testing.T) {
	c, _ := newTestClient(t, map[string]fakeResponse{
		"GET repos/o/r/rulesets?per_page=100": {body: `[{"id":7,"name":"main","source_type":"Repository"}]`},
		"PUT repos/o/r/rulesets/7":            {body: `{}`},
	})
	params := map[string]any{"max_coverage_drop": nil}
	rs := config.Ruleset{Target: "branch", Rules: []config.Rule{{Type: "code_coverage", Parameters: params}}}
	if err := c.UpsertRuleset(context.Background(), "o", "r", "main", rs); err != nil {
		t.Fatalf("UpsertRuleset() error = %v", err)
	}
	if want := map[string]any{"max_coverage_drop": nil}; !reflect.DeepEqual(params, want) {
		t.Errorf("parameters = %v, want %v", params, want)
	}
}

func TestDeleteActionsPolicy_NotFound(t *testing.T) {
	c, _ := newTestClient(t, map[string]fakeResponse{"GET repos/o/r/actions/policies?per_page=100": {body: `{"total_count":0,"policies":[]}`}})
	if err := c.DeleteActionsPolicy(context.Background(), "o", "r", "missing"); err == nil {
		t.Error("DeleteActionsPolicy() error = nil, want error")
	}
}

func TestDeleteRuleset_NotFound(t *testing.T) {
	c, _ := newTestClient(t, map[string]fakeResponse{"GET repos/o/r/rulesets?per_page=100": {body: `[]`}})
	if err := c.DeleteRuleset(context.Background(), "o", "r", "missing"); err == nil {
		t.Error("DeleteRuleset() error = nil, want error")
	}
}
