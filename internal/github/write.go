package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	gogithub "github.com/google/go-github/v93/github"

	"github.com/usadamasa/gh-manage/internal/config"
)

// UpdateRepository PATCHes only the given fields of owner/name.
func (c *Client) UpdateRepository(ctx context.Context, owner, name string, fields map[string]any) error {
	return c.do(ctx, http.MethodPatch, repoPath(owner, name), fields, nil)
}

// CreateRepository creates name under the authenticated user with an initial commit.
// 作成時は visibility と description だけを渡し、残りの設定は続く PATCH で入れる。
func (c *Client) CreateRepository(ctx context.Context, name string, r config.Repository) error {
	body := gogithub.CreateRepositoryRequest{Name: name, AutoInit: new(true), Description: r.Description}
	if r.Visibility != nil {
		body.Private = new(*r.Visibility == "private")
	}
	_, _, err := c.api.Repositories.Create(ctx, "", body)
	return wrap("create repository "+name, err)
}

// SetTopics replaces the topics of owner/name.
func (c *Client) SetTopics(ctx context.Context, owner, name string, topics []string) error {
	_, _, err := c.api.Repositories.ReplaceAllTopics(ctx, owner, name, topics)
	return wrap("set topics", err)
}

func rulesetsPath(owner, repo string) string {
	return repoPath(owner, repo) + "/rulesets"
}

func actionsPoliciesPath(owner, repo string) string {
	return repoPath(owner, repo) + "/actions/policies"
}

// upsert PUTs body to path/<id> if name is in ids, or POSTs it to path.
func (c *Client) upsert(ctx context.Context, path string, ids map[string]int64, name string, body any) error {
	if id, ok := ids[name]; ok {
		return c.do(ctx, http.MethodPut, fmt.Sprintf("%s/%d", path, id), body, nil)
	}
	return c.do(ctx, http.MethodPost, path, body, nil)
}

// UpsertRuleset updates the repository ruleset called rulesetName, or creates it.
func (c *Client) UpsertRuleset(ctx context.Context, owner, repo, rulesetName string, rs config.Ruleset) error {
	ids, err := c.rulesetIDs(ctx, owner, repo)
	if err != nil {
		return err
	}
	rs.Rules = withoutNullParameters(rs.Rules)
	return c.upsert(ctx, rulesetsPath(owner, repo), ids, rulesetName, struct {
		config.Ruleset
		Name string `json:"name"`
	}{rs, rulesetName})
}

// withoutNullParameters copies rules leaving out parameters whose value is null.
// GET は値の無いキーを null で返すが、PUT と POST は null を 422 で拒む (code_coverage の max_coverage_drop など)。
func withoutNullParameters(rules []config.Rule) []config.Rule {
	out := make([]config.Rule, len(rules))
	for i, r := range rules {
		out[i] = r
		if r.Parameters == nil {
			continue
		}
		out[i].Parameters = make(map[string]any, len(r.Parameters))
		for k, v := range r.Parameters {
			if v != nil {
				out[i].Parameters[k] = v
			}
		}
	}
	return out
}

// DeleteRuleset deletes the repository ruleset called rulesetName.
func (c *Client) DeleteRuleset(ctx context.Context, owner, repo, rulesetName string) error {
	ids, err := c.rulesetIDs(ctx, owner, repo)
	if err != nil {
		return err
	}
	id, ok := ids[rulesetName]
	if !ok {
		return fmt.Errorf("%s/%s: ruleset %q が無い", owner, repo, rulesetName)
	}
	_, err = c.api.Repositories.DeleteRuleset(ctx, owner, repo, id)
	return wrap("delete ruleset "+rulesetName, err)
}

// UpsertActionsPolicy updates the repository Actions policy called policyName, or creates it.
func (c *Client) UpsertActionsPolicy(ctx context.Context, owner, repo, policyName string, p config.ActionsPolicy) error {
	ids, err := c.actionsPolicyIDs(ctx, owner, repo)
	if err != nil {
		return err
	}
	return c.upsert(ctx, actionsPoliciesPath(owner, repo), ids, policyName, struct {
		config.ActionsPolicy
		Name string `json:"name"`
	}{p, policyName})
}

// DeleteActionsPolicy deletes the repository Actions policy called policyName.
func (c *Client) DeleteActionsPolicy(ctx context.Context, owner, repo, policyName string) error {
	ids, err := c.actionsPolicyIDs(ctx, owner, repo)
	if err != nil {
		return err
	}
	id, ok := ids[policyName]
	if !ok {
		return fmt.Errorf("%s/%s: actions policy %q が無い", owner, repo, policyName)
	}
	_, err = c.api.Actions.DeleteRepositoryPolicy(ctx, owner, repo, id)
	return wrap("delete actions policy "+policyName, err)
}

// UpsertLabel updates the label called labelName, or creates it.
func (c *Client) UpsertLabel(ctx context.Context, owner, repo, labelName string, l config.Label) error {
	var live config.Settings
	if err := c.readLabels(ctx, owner, repo, &live); err != nil {
		return err
	}
	if _, ok := live.Labels[labelName]; ok {
		_, _, err := c.api.Issues.UpdateLabel(ctx, owner, repo, url.PathEscape(labelName),
			gogithub.UpdateIssueLabelRequest{Color: &l.Color, Description: &l.Description})
		return wrap("update label "+labelName, err)
	}
	_, _, err := c.api.Issues.CreateLabel(ctx, owner, repo,
		gogithub.CreateIssueLabelRequest{Name: labelName, Color: &l.Color, Description: &l.Description})
	return wrap("create label "+labelName, err)
}

// DeleteLabel deletes the label called labelName.
// go-github は名前を escape しない。label 名には空白や : や / が入る。
func (c *Client) DeleteLabel(ctx context.Context, owner, repo, labelName string) error {
	_, err := c.api.Issues.DeleteLabel(ctx, owner, repo, url.PathEscape(labelName))
	return wrap("delete label "+labelName, err)
}

// CreateVariable creates the Actions variable name.
func (c *Client) CreateVariable(ctx context.Context, owner, repo, name, value string) error {
	_, err := c.api.Actions.CreateRepoVariable(ctx, owner, repo, gogithub.ActionsCreateVariableRequest{Name: name, Value: value})
	return wrap("create variable "+name, err)
}

// UpdateVariable replaces the value of the Actions variable name.
func (c *Client) UpdateVariable(ctx context.Context, owner, repo, name, value string) error {
	_, err := c.api.Actions.UpdateRepoVariable(ctx, owner, repo, name, gogithub.ActionsUpdateVariableRequest{Name: &name, Value: &value})
	return wrap("update variable "+name, err)
}

// DeleteVariable deletes the Actions variable name.
func (c *Client) DeleteVariable(ctx context.Context, owner, repo, name string) error {
	_, err := c.api.Actions.DeleteRepoVariable(ctx, owner, repo, name)
	return wrap("delete variable "+name, err)
}
