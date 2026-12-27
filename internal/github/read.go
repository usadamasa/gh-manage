package github

import (
	"context"
	"fmt"
	"net/http"

	gogithub "github.com/google/go-github/v93/github"

	"github.com/usadamasa/gh-manage/internal/config"
)

// maxPerPage is the page size of every list except variables.
const maxPerPage = 100

// Repo is an entry of the owner's repository list.
type Repo struct {
	Name     string
	Archived bool
	Fork     bool
}

// CurrentUser returns the login of the token's owner.
func (c *Client) CurrentUser(ctx context.Context) (string, error) {
	u, _, err := c.api.Users.Get(ctx, "")
	if err != nil {
		return "", wrap("get user", err)
	}
	return u.GetLogin(), nil
}

// ListOwnedRepos lists every repository the token's owner owns, archived and forks included.
func (c *Client) ListOwnedRepos(ctx context.Context) ([]Repo, error) {
	opts := &gogithub.RepositoryListByAuthenticatedUserOptions{
		Affiliation: "owner",
		ListOptions: gogithub.ListOptions{PerPage: maxPerPage},
	}
	var out []Repo
	for r, err := range c.api.Repositories.ListByAuthenticatedUserIter(ctx, opts) {
		if err != nil {
			return nil, wrap("list repositories", err)
		}
		out = append(out, Repo{Name: r.GetName(), Archived: r.GetArchived(), Fork: r.GetFork()})
	}
	return out, nil
}

// FetchSettings reads the live settings of owner/name in the shape of config.Settings.
// secret は値を読めないので名前だけ返し、from_env には同じ名前を入れる。
func (c *Client) FetchSettings(ctx context.Context, owner, name string) (*config.Settings, error) {
	s := &config.Settings{}
	steps := []func() error{
		func() error { return c.readRepository(ctx, owner, name, s) },
		func() error { return c.readSecurity(ctx, owner, name, s) },
		func() (err error) { s.DependabotRunner, err = c.readDependabotRunner(ctx, owner, name); return err },
		func() error { return c.readRulesets(ctx, owner, name, s) },
		func() error { return c.readActionsPolicies(ctx, owner, name, s) },
		func() error { return c.readVariables(ctx, owner, name, s) },
		func() (err error) { s.Secrets, err = c.readSecretNames(ctx, owner, name, SecretsActions); return err },
		func() (err error) {
			s.DependabotSecrets, err = c.readSecretNames(ctx, owner, name, SecretsDependabot)
			return err
		},
		func() error { return c.readLabels(ctx, owner, name, s) },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return nil, fmt.Errorf("%s/%s: %w", owner, name, err)
		}
	}
	return s, nil
}

func (c *Client) readRepository(ctx context.Context, owner, name string, s *config.Settings) error {
	var repo struct {
		config.Repository
		Topics []string `json:"topics"`
		// private では null が返る
		SecurityAndAnalysis *gogithub.SecurityAndAnalysis `json:"security_and_analysis"`
	}
	if err := c.do(ctx, http.MethodGet, repoPath(owner, name), nil, &repo); err != nil {
		return err
	}
	s.Repository = repo.Repository
	s.Security.SecretScanning = featureEnabled(repo.SecurityAndAnalysis.GetSecretScanning().GetStatus())
	s.Security.SecretScanningPushProtection = featureEnabled(repo.SecurityAndAnalysis.GetSecretScanningPushProtection().GetStatus())
	if len(repo.Topics) > 0 {
		s.Topics = repo.Topics
	}
	return nil
}

func (c *Client) readRulesets(ctx context.Context, owner, repo string, s *config.Settings) error {
	ids, err := c.rulesetIDs(ctx, owner, repo)
	if err != nil {
		return err
	}
	s.Rulesets, err = readDetails[config.Ruleset](ctx, c, rulesetsPath(owner, repo), ids)
	return err
}

func (c *Client) readActionsPolicies(ctx context.Context, owner, repo string, s *config.Settings) error {
	ids, err := c.actionsPolicyIDs(ctx, owner, repo)
	if err != nil {
		return err
	}
	s.ActionsPolicies, err = readDetails[config.ActionsPolicy](ctx, c, actionsPoliciesPath(owner, repo), ids)
	return err
}

// readDetails GETs path/<id> for every name in ids. 一覧は conditions と rules を返さない。
func readDetails[T any](ctx context.Context, c *Client, path string, ids map[string]int64) (map[string]T, error) {
	var out map[string]T
	for name, id := range ids {
		var detail T
		if err := c.do(ctx, http.MethodGet, fmt.Sprintf("%s/%d", path, id), nil, &detail); err != nil {
			return nil, err
		}
		if out == nil {
			out = map[string]T{}
		}
		out[name] = detail
	}
	return out, nil
}

// rulesetIDs maps the names of the repository's own rulesets to their ids.
// organization などの上位から継承した ruleset はこのリポジトリでは管理しない。
func (c *Client) rulesetIDs(ctx context.Context, owner, repo string) (map[string]int64, error) {
	ids := map[string]int64{}
	opts := &gogithub.RepositoryListRulesetsOptions{ListOptions: gogithub.ListOptions{PerPage: maxPerPage}}
	for {
		list, resp, err := c.api.Repositories.GetAllRulesets(ctx, owner, repo, opts)
		if err != nil {
			return nil, wrap("list rulesets", err)
		}
		for _, rs := range list {
			if t := rs.SourceType; t != nil && *t == gogithub.RulesetSourceTypeRepository {
				ids[rs.Name] = rs.GetID()
			}
		}
		if resp.NextPage == 0 {
			return ids, nil
		}
		opts.Page = resp.NextPage
	}
}

// actionsPolicyIDs maps the names of the policies defined on the repository itself to their ids (上位から継承したものは除く)。
func (c *Client) actionsPolicyIDs(ctx context.Context, owner, repo string) (map[string]int64, error) {
	ids := map[string]int64{}
	opts := &gogithub.ActionsPolicyListOptions{ListOptions: gogithub.ListOptions{PerPage: maxPerPage}}
	for p, err := range c.api.Actions.ListRepositoryPoliciesIter(ctx, owner, repo, opts) {
		if err != nil {
			return nil, wrap("list actions policies", err)
		}
		if p.SourceType == gogithub.RulesetSourceTypeRepository {
			ids[p.Name] = p.ID
		}
	}
	return ids, nil
}

func (c *Client) readVariables(ctx context.Context, owner, repo string, s *config.Settings) error {
	// variables の per_page の上限は 30
	for v, err := range c.api.Actions.ListRepoVariablesIter(ctx, owner, repo, &gogithub.ListOptions{PerPage: 30}) {
		if err != nil {
			return wrap("list variables", err)
		}
		if s.Variables == nil {
			s.Variables = config.Variables{}
		}
		s.Variables[v.Name] = config.Variable{Value: v.Value}
	}
	return nil
}

func (c *Client) readLabels(ctx context.Context, owner, repo string, s *config.Settings) error {
	for l, err := range c.api.Issues.ListLabelsIter(ctx, owner, repo, &gogithub.ListOptions{PerPage: maxPerPage}) {
		if err != nil {
			return wrap("list labels", err)
		}
		if s.Labels == nil {
			s.Labels = map[string]config.Label{}
		}
		s.Labels[l.Name] = config.Label{Color: l.Color, Description: l.GetDescription()}
	}
	return nil
}

func (c *Client) readSecretNames(ctx context.Context, owner, repo string, store SecretStore) (config.Secrets, error) {
	api, err := c.secrets(store)
	if err != nil {
		return nil, err
	}
	var out config.Secrets
	for sec, err := range api.ListRepoSecretsIter(ctx, owner, repo, &gogithub.ListOptions{PerPage: maxPerPage}) {
		if err != nil {
			return nil, wrap(fmt.Sprintf("list %s secrets", store), err)
		}
		if out == nil {
			out = config.Secrets{}
		}
		out[sec.Name] = config.Secret{FromEnv: sec.Name}
	}
	return out, nil
}
