package github

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/usadamasa/gh-manage/internal/config"
)

// fakeResponse is a canned response for one "METHOD path?query" key. query はキーの順に並べる。
type fakeResponse struct {
	status int
	body   string
	header map[string]string
}

// fakeTransport answers requests from a table instead of the network.
// httptest.NewServer は sandbox で bind できないので RoundTripper を差し替える。
type fakeTransport struct {
	responses map[string]fakeResponse
	requests  []*http.Request
	// calls records "METHOD path body" of every request other than GET. body はキーを並べ替えた JSON。
	calls []string
}

// sortKeys re-encodes a JSON body with sorted keys. JSON でなければそのまま返す。
func sortKeys(body []byte) string {
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return string(body)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return string(body)
	}
	return string(b)
}

func (f *fakeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	f.requests = append(f.requests, req)
	if req.Method != http.MethodGet {
		var body []byte
		if req.Body != nil {
			body, _ = io.ReadAll(req.Body)
		}
		f.calls = append(f.calls, strings.TrimSpace(req.Method+" "+strings.TrimPrefix(req.URL.Path, "/")+" "+sortKeys(body)))
	}
	key := req.Method + " " + strings.TrimPrefix(req.URL.Path, "/")
	if req.URL.RawQuery != "" {
		key += "?" + req.URL.Query().Encode()
	}
	r, ok := f.responses[key]
	if !ok {
		r = fakeResponse{status: http.StatusNotFound, body: `{"message":"Not Found: ` + key + `"}`}
	}
	if r.status == 0 {
		r.status = http.StatusOK
	}
	h := http.Header{"Content-Type": []string{"application/json; charset=utf-8"}}
	for k, v := range r.header {
		h.Set(k, v)
	}
	return &http.Response{
		StatusCode: r.status,
		Status:     http.StatusText(r.status),
		Header:     h,
		Body:       io.NopCloser(strings.NewReader(r.body)),
		Request:    req,
	}, nil
}

func newTestClient(t *testing.T, responses map[string]fakeResponse) (*Client, *fakeTransport) {
	t.Helper()
	ft := &fakeTransport{responses: responses}
	c, err := New(Options{Token: "test-token", Transport: ft})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return c, ft
}

func TestNew_Token(t *testing.T) {
	tests := []struct {
		name string
		opt  string
		env  string
		want string
	}{
		{name: "Options.Token を使う", opt: "opt-token", env: "env-token", want: "opt-token"},
		{name: "無ければ GH_TOKEN を使う", opt: "", env: "env-token", want: "env-token"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GH_TOKEN", tt.env)
			ft := &fakeTransport{responses: map[string]fakeResponse{"GET user": {body: `{"login":"octo"}`}}}
			c, err := New(Options{Token: tt.opt, Transport: ft})
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			if _, err := c.CurrentUser(context.Background()); err != nil {
				t.Fatalf("CurrentUser() error = %v", err)
			}
			// scheme は token と Bearer のどちらでも GitHub が受け付ける
			if _, got, _ := strings.Cut(ft.requests[0].Header.Get("Authorization"), " "); got != tt.want {
				t.Errorf("token in Authorization = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCurrentUser(t *testing.T) {
	c, _ := newTestClient(t, map[string]fakeResponse{"GET user": {body: `{"login":"usadamasa"}`}})
	got, err := c.CurrentUser(context.Background())
	if err != nil {
		t.Fatalf("CurrentUser() error = %v", err)
	}
	if got != "usadamasa" {
		t.Errorf("CurrentUser() = %q, want usadamasa", got)
	}
}

func TestListOwnedRepos_Paginates(t *testing.T) {
	c, _ := newTestClient(t, map[string]fakeResponse{
		"GET user/repos?affiliation=owner&per_page=100": {
			body:   `[{"name":"a","archived":false,"fork":false},{"name":"b","archived":true,"fork":false}]`,
			header: map[string]string{"Link": `<https://api.github.com/user/repos?affiliation=owner&per_page=100&page=2>; rel="next", <https://api.github.com/user/repos?affiliation=owner&per_page=100&page=2>; rel="last"`},
		},
		"GET user/repos?affiliation=owner&page=2&per_page=100": {
			body: `[{"name":"c","archived":false,"fork":true}]`,
		},
	})
	got, err := c.ListOwnedRepos(context.Background())
	if err != nil {
		t.Fatalf("ListOwnedRepos() error = %v", err)
	}
	want := []Repo{{Name: "a"}, {Name: "b", Archived: true}, {Name: "c", Fork: true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ListOwnedRepos() = %+v, want %+v", got, want)
	}
}

func TestFetchSettings(t *testing.T) {
	c, _ := newTestClient(t, map[string]fakeResponse{
		"GET repos/o/r": {
			body: `{"name":"r","description":"desc","homepage":null,"visibility":"public","private":false,
				"has_issues":true,"has_wiki":false,"delete_branch_on_merge":true,"topics":["go","cli"]}`,
			header: map[string]string{"X-RateLimit-Remaining": "4999"},
		},
		"GET repos/o/r/rulesets?per_page=100": {
			body: `[{"id":1,"name":"main","source_type":"Repository"},{"id":2,"name":"org","source_type":"Organization"}]`,
		},
		"GET repos/o/r/rulesets/1": {
			body: `{"id":1,"name":"main","target":"branch","enforcement":"active","source_type":"Repository",
				"bypass_actors":[{"actor_id":5,"actor_type":"RepositoryRole","bypass_mode":"always"}],
				"conditions":{"ref_name":{"include":["~DEFAULT_BRANCH"],"exclude":[]}},
				"rules":[{"type":"deletion"},{"type":"pull_request","parameters":{"required_approving_review_count":0}}]}`,
		},
		// 一覧は conditions と rules を返さない (2026-11 の実 API)。中身は個別の GET で読む
		"GET repos/o/r/actions/policies?per_page=100": {
			body: `{"total_count":2,"policies":[
				{"id":3,"name":"allow-prt","target":"actions","source_type":"Repository","source":"o/r","enforcement":"active",
					"node_id":"x","created_at":"2026-11-29T00:00:00Z","updated_at":"2026-11-29T00:00:00Z"},
				{"id":4,"name":"org","target":"actions","source_type":"Enterprise","source":"e","enforcement":"active"}]}`,
		},
		"GET repos/o/r/actions/policies/3": {
			body: `{"id":3,"name":"allow-prt","target":"actions","source_type":"Repository","source":"o/r","enforcement":"active",
				"conditions":{"workflow_path":{"exclude":[],"include":[".github/workflows/a.yml"]}},
				"rules":[{"type":"restrict_action_events","parameters":{"allowed_events":["pull_request_target"]}}],
				"node_id":"x","created_at":"2026-11-29T00:00:00Z","updated_at":"2026-11-29T00:00:00Z"}`,
		},
		"GET repos/o/r/actions/variables?per_page=30": {
			body: `{"total_count":1,"variables":[{"name":"GO_VERSION","value":"1.25"}]}`,
		},
		"GET repos/o/r/actions/secrets?per_page=100": {
			body: `{"total_count":1,"secrets":[{"name":"TAGPR_PRIVATE_KEY","created_at":"2026-01-01T00:00:00Z"}]}`,
		},
		"GET repos/o/r/dependabot/secrets?per_page=100": {
			body: `{"total_count":0,"secrets":[]}`,
		},
		"GET repos/o/r/labels?per_page=100": {
			body: `[{"id":1,"name":"bug","color":"d73a4a","description":"Something isn't working","default":true},
				{"id":2,"name":"tagpr","color":"ededed","description":null,"default":false}]`,
			header: map[string]string{"X-RateLimit-Remaining": "4990"},
		},
		"GET repos/o/r/private-vulnerability-reporting": {body: `{"enabled":true}`},
		"GET repos/o/r/vulnerability-alerts":            {status: http.StatusNoContent},
		"GET repos/o/r/automated-security-fixes":        {body: `{"enabled":true,"paused":false}`},
		"GET repos/o/r/dependabot/runner-settings":      {body: `{"runner_type":"standard","runner_labels":[],"runner_group":null}`},
		"GET repos/o/r/code-scanning/default-setup":     {body: `{"state":"configured","languages":["go"]}`},
	})
	got, err := c.FetchSettings(context.Background(), "o", "r")
	if err != nil {
		t.Fatalf("FetchSettings() error = %v", err)
	}
	want := &config.Settings{
		DependabotRunner: "standard",
		Repository: config.Repository{
			Description:         new("desc"),
			Visibility:          new("public"),
			HasIssues:           new(true),
			HasWiki:             new(false),
			DeleteBranchOnMerge: new(true),
		},
		Topics: []string{"go", "cli"},
		Security: config.Security{
			PrivateVulnerabilityReporting: new(true),
			DependabotAlerts:              new(true),
			DependabotSecurityUpdates:     new(true),
			CodeQLDefaultSetup:            new(true),
		},
		Rulesets: map[string]config.Ruleset{
			"main": {
				Target:       "branch",
				Enforcement:  "active",
				BypassActors: []config.BypassActor{{ActorID: new(int64(5)), ActorType: "RepositoryRole", BypassMode: "always"}},
				Conditions: &config.Conditions{RefName: &config.RefName{
					Include: []string{"~DEFAULT_BRANCH"},
					Exclude: []string{},
				}},
				Rules: []config.Rule{
					{Type: "deletion"},
					{Type: "pull_request", Parameters: map[string]any{"required_approving_review_count": float64(0)}},
				},
			},
		},
		ActionsPolicies: map[string]config.ActionsPolicy{
			"allow-prt": {
				Enforcement: "active",
				Conditions: &config.ActionsPolicyConditions{WorkflowPath: &config.WorkflowPath{
					Include: []string{".github/workflows/a.yml"},
					Exclude: []string{},
				}},
				Rules: []config.Rule{
					{Type: "restrict_action_events", Parameters: map[string]any{"allowed_events": []any{"pull_request_target"}}},
				},
			},
		},
		Variables: config.Variables{"GO_VERSION": {Value: "1.25"}},
		Secrets:   config.Secrets{"TAGPR_PRIVATE_KEY": {FromEnv: "TAGPR_PRIVATE_KEY"}},
		Labels: map[string]config.Label{
			"bug":   {Color: "d73a4a", Description: "Something isn't working"},
			"tagpr": {Color: "ededed"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FetchSettings() =\n%#v\nwant\n%#v", got, want)
	}
	if got := c.RateLimitRemaining(); got != "4990" {
		t.Errorf("RateLimitRemaining() = %q, want 4990", got)
	}
}

// nextPage is the header of a list response that has page 2.
func nextPage(path string) map[string]string {
	return map[string]string{"Link": `<https://api.github.com/` + path + `&page=2>; rel="next"`}
}

// TestFetchSettings_Paginates checks that every list is read to its last page.
func TestFetchSettings_Paginates(t *testing.T) {
	responses := map[string]fakeResponse{
		"GET repos/o/r":                            {body: `{"visibility":"private"}`},
		"GET repos/o/r/vulnerability-alerts":       {status: http.StatusNoContent},
		"GET repos/o/r/automated-security-fixes":   {body: `{"enabled":true}`},
		"GET repos/o/r/dependabot/runner-settings": {body: `{"runner_type":"standard","runner_labels":[],"runner_group":null}`},
		"GET repos/o/r/rulesets/1":                 {body: `{"target":"branch","enforcement":"active"}`},
		"GET repos/o/r/rulesets/2":                 {body: `{"target":"tag","enforcement":"active"}`},
		"GET repos/o/r/actions/policies/1":         {body: `{"enforcement":"active"}`},
		"GET repos/o/r/actions/policies/2":         {body: `{"enforcement":"disabled"}`},
	}
	for _, l := range []struct{ path, perPage, page1, page2 string }{
		{"rulesets", "100", `[{"id":1,"name":"a","source_type":"Repository"}]`, `[{"id":2,"name":"b","source_type":"Repository"}]`},
		{"actions/policies", "100", `{"policies":[{"id":1,"name":"a","source_type":"Repository"}]}`, `{"policies":[{"id":2,"name":"b","source_type":"Repository"}]}`},
		{"actions/variables", "30", `{"variables":[{"name":"A","value":"1"}]}`, `{"variables":[{"name":"B","value":"2"}]}`},
		{"actions/secrets", "100", `{"secrets":[{"name":"A"}]}`, `{"secrets":[{"name":"B"}]}`},
		{"dependabot/secrets", "100", `{"secrets":[{"name":"A"}]}`, `{"secrets":[{"name":"B"}]}`},
		{"labels", "100", `[{"name":"a","color":"000000"}]`, `[{"name":"b","color":"ffffff"}]`},
	} {
		path := "repos/o/r/" + l.path
		responses["GET "+path+"?per_page="+l.perPage] = fakeResponse{body: l.page1, header: nextPage(path + "?per_page=" + l.perPage)}
		responses["GET "+path+"?page=2&per_page="+l.perPage] = fakeResponse{body: l.page2}
	}
	c, _ := newTestClient(t, responses)
	got, err := c.FetchSettings(context.Background(), "o", "r")
	if err != nil {
		t.Fatalf("FetchSettings() error = %v", err)
	}
	want := &config.Settings{
		DependabotRunner:  "standard",
		Repository:        config.Repository{Visibility: new("private")},
		Security:          config.Security{DependabotAlerts: new(true), DependabotSecurityUpdates: new(true)},
		Rulesets:          map[string]config.Ruleset{"a": {Target: "branch", Enforcement: "active"}, "b": {Target: "tag", Enforcement: "active"}},
		ActionsPolicies:   map[string]config.ActionsPolicy{"a": {Enforcement: "active"}, "b": {Enforcement: "disabled"}},
		Variables:         config.Variables{"A": {Value: "1"}, "B": {Value: "2"}},
		Secrets:           config.Secrets{"A": {FromEnv: "A"}, "B": {FromEnv: "B"}},
		DependabotSecrets: config.Secrets{"A": {FromEnv: "A"}, "B": {FromEnv: "B"}},
		Labels:            map[string]config.Label{"a": {Color: "000000"}, "b": {Color: "ffffff"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FetchSettings() =\n%#v\nwant\n%#v", got, want)
	}
}

// TestFetchSettings_KeepsRules checks that rules come back as the API returned them:
// the order, a type and a key that no client library knows, an empty list and null.
func TestFetchSettings_KeepsRules(t *testing.T) {
	rules := `[
		{"type":"pull_request","parameters":{"brand_new_key":true,"required_reviewers":[]}},
		{"type":"brand_new_rule","parameters":{"level":"high"}},
		{"type":"code_coverage","parameters":{"max_coverage_drop":null}},
		{"type":"deletion"}]`
	responses := emptyRepo()
	maps.Copy(responses, map[string]fakeResponse{
		"GET repos/o/r":                               {body: `{"visibility":"private"}`},
		"GET repos/o/r/vulnerability-alerts":          {status: http.StatusNoContent},
		"GET repos/o/r/automated-security-fixes":      {body: `{"enabled":true}`},
		"GET repos/o/r/dependabot/runner-settings":    {body: `{"runner_type":"standard","runner_labels":[],"runner_group":null}`},
		"GET repos/o/r/rulesets?per_page=100":         {body: `[{"id":1,"name":"main","source_type":"Repository"}]`},
		"GET repos/o/r/rulesets/1":                    {body: `{"target":"branch","enforcement":"active","rules":` + rules + `}`},
		"GET repos/o/r/actions/policies?per_page=100": {body: `{"policies":[{"id":2,"name":"p","source_type":"Repository"}]}`},
		"GET repos/o/r/actions/policies/2":            {body: `{"enforcement":"active","rules":` + rules + `}`},
	})
	c, _ := newTestClient(t, responses)
	got, err := c.FetchSettings(context.Background(), "o", "r")
	if err != nil {
		t.Fatalf("FetchSettings() error = %v", err)
	}
	want := []config.Rule{
		{Type: "pull_request", Parameters: map[string]any{"brand_new_key": true, "required_reviewers": []any{}}},
		{Type: "brand_new_rule", Parameters: map[string]any{"level": "high"}},
		{Type: "code_coverage", Parameters: map[string]any{"max_coverage_drop": nil}},
		{Type: "deletion"},
	}
	if got := got.Rulesets["main"].Rules; !reflect.DeepEqual(got, want) {
		t.Errorf("ruleset rules =\n%#v\nwant\n%#v", got, want)
	}
	if got := got.ActionsPolicies["p"].Rules; !reflect.DeepEqual(got, want) {
		t.Errorf("actions policy rules =\n%#v\nwant\n%#v", got, want)
	}
}

func TestFetchSettings_Error(t *testing.T) {
	c, _ := newTestClient(t, map[string]fakeResponse{})
	_, err := c.FetchSettings(context.Background(), "o", "missing")
	if err == nil || !strings.Contains(err.Error(), "o/missing") {
		t.Errorf("FetchSettings() error = %v, want error naming o/missing", err)
	}
}
