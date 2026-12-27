package github

import (
	"context"
	"errors"
	"net/http"

	"github.com/usadamasa/gh-manage/internal/config"
)

// runnerTypeLabeled is the runner_type of repositories that run Dependabot on runners with a label.
const runnerTypeLabeled = "labeled"

// dependabotRunnerSettings is the body of dependabot/runner-settings.
// runner_group は個人アカウントに無いので読み書きしない。
type dependabotRunnerSettings struct {
	RunnerType   string   `json:"runner_type"`
	RunnerLabels []string `json:"runner_labels,omitempty"`
}

func dependabotRunnerPath(owner, repo string) string {
	return repoPath(owner, repo) + "/dependabot/runner-settings"
}

// readDependabotRunner returns the runner of Dependabot in the shape of config.Settings.DependabotRunner.
func (c *Client) readDependabotRunner(ctx context.Context, owner, repo string) (string, error) {
	var body dependabotRunnerSettings
	if err := c.do(ctx, http.MethodGet, dependabotRunnerPath(owner, repo), nil, &body); err != nil {
		return "", err
	}
	if body.RunnerType != runnerTypeLabeled {
		return config.DependabotRunnerStandard, nil
	}
	if len(body.RunnerLabels) == 0 {
		return "", errors.New("get dependabot runner: labeled なのに runner_labels が空")
	}
	return body.RunnerLabels[0], nil
}

// SetDependabotRunner makes Dependabot of owner/repo run on runner: config.DependabotRunnerStandard or a runner label.
func (c *Client) SetDependabotRunner(ctx context.Context, owner, repo, runner string) error {
	// standard では runner_labels を送るとエラーになる
	body := dependabotRunnerSettings{RunnerType: config.DependabotRunnerStandard}
	if runner != config.DependabotRunnerStandard {
		body = dependabotRunnerSettings{RunnerType: runnerTypeLabeled, RunnerLabels: []string{runner}}
	}
	return c.do(ctx, http.MethodPut, dependabotRunnerPath(owner, repo), body, nil)
}
