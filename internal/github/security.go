package github

import (
	"context"
	"errors"

	gogithub "github.com/google/go-github/v94/github"

	"github.com/usadamasa/gh-manage/internal/config"
)

// featureEnabled reads a status of security_and_analysis. 空 (応答に無い) なら nil を返す。
func featureEnabled(status string) *bool {
	if status == "" {
		return nil
	}
	return new(status == "enabled")
}

func featureStatus(enabled bool) *string {
	if enabled {
		return new("enabled")
	}
	return new("disabled")
}

// readSecurity fills the security features that have their own endpoints. secret scanning は readRepository が入れる。
// private では使えない設定の GET が 403 / 404 になるので読まない (権限不足の 403 と混ざらないようにする)。
func (c *Client) readSecurity(ctx context.Context, owner, repo string, s *config.Settings) error {
	alerts, _, err := c.api.Repositories.GetVulnerabilityAlerts(ctx, owner, repo)
	if err != nil {
		return wrap("get dependabot alerts", err)
	}
	s.Security.DependabotAlerts = &alerts
	fixes, _, err := c.api.Repositories.GetAutomatedSecurityFixes(ctx, owner, repo)
	if err != nil && !isNotFound(err) {
		return wrap("get dependabot security updates", err)
	}
	// 404 は無効を表し、fixes は nil になる
	s.Security.DependabotSecurityUpdates = new(fixes.GetEnabled())
	if v := s.Repository.Visibility; v != nil && *v == "private" {
		return nil
	}
	reporting, _, err := c.api.Repositories.IsPrivateReportingEnabled(ctx, owner, repo)
	if err != nil {
		return wrap("get private vulnerability reporting", err)
	}
	s.Security.PrivateVulnerabilityReporting = &reporting
	s.Security.CodeQLDefaultSetup, err = c.readCodeQLDefaultSetup(ctx, owner, repo)
	return err
}

// readCodeQLDefaultSetup returns nil when the repository has no language that CodeQL can analyze.
// 未設定のときの languages は、有効にしたら対象になる言語を表す。
func (c *Client) readCodeQLDefaultSetup(ctx context.Context, owner, repo string) (*bool, error) {
	setup, _, err := c.api.CodeScanning.GetDefaultSetupConfiguration(ctx, owner, repo)
	if err != nil {
		return nil, wrap("get codeql default setup", err)
	}
	configured := setup.GetState() == "configured"
	if !configured && len(setup.Languages) == 0 {
		return nil, nil //nolint:nilnil // nil は「このリポジトリでは使えない」を表す値
	}
	return &configured, nil
}

// UpdateSecurity writes the non-nil fields of sec.
// security updates は alerts が有効なことを前提にするので後に書く。
// CodeQL は検証の workflow が走って失敗しうるので、ほかの設定を書き終えてから最後に書く。
func (c *Client) UpdateSecurity(ctx context.Context, owner, repo string, sec config.Security) error {
	repos := c.api.Repositories
	if err := toggle(ctx, owner, repo, sec.DependabotAlerts, repos.EnableVulnerabilityAlerts, repos.DisableVulnerabilityAlerts); err != nil {
		return wrap("update dependabot alerts", err)
	}
	if err := toggle(ctx, owner, repo, sec.DependabotSecurityUpdates, repos.EnableAutomatedSecurityFixes, repos.DisableAutomatedSecurityFixes); err != nil {
		return wrap("update dependabot security updates", err)
	}
	if err := c.updateSecretScanning(ctx, owner, repo, sec); err != nil {
		return err
	}
	if err := toggle(ctx, owner, repo, sec.PrivateVulnerabilityReporting, repos.EnablePrivateReporting, repos.DisablePrivateReporting); err != nil {
		return wrap("update private vulnerability reporting", err)
	}
	return c.updateCodeQLDefaultSetup(ctx, owner, repo, sec.CodeQLDefaultSetup)
}

func (c *Client) updateSecretScanning(ctx context.Context, owner, repo string, sec config.Security) error {
	if sec.SecretScanning == nil && sec.SecretScanningPushProtection == nil {
		return nil
	}
	var body gogithub.SecurityAndAnalysis
	if v := sec.SecretScanning; v != nil {
		body.SecretScanning = &gogithub.SecretScanning{Status: featureStatus(*v)}
	}
	if v := sec.SecretScanningPushProtection; v != nil {
		body.SecretScanningPushProtection = &gogithub.SecretScanningPushProtection{Status: featureStatus(*v)}
	}
	_, _, err := c.api.Repositories.Update(ctx, owner, repo, gogithub.UpdateRepositoryRequest{SecurityAndAnalysis: &body})
	return wrap("update secret scanning", err)
}

func (c *Client) updateCodeQLDefaultSetup(ctx context.Context, owner, repo string, enabled *bool) error {
	if enabled == nil {
		return nil
	}
	state := "not-configured"
	if *enabled {
		state = "configured"
	}
	_, _, err := c.api.CodeScanning.UpdateDefaultSetupConfiguration(ctx, owner, repo, gogithub.UpdateDefaultSetupConfigurationRequest{State: &state})
	// go-github は 202 (受け付けて非同期に処理する) もエラーで返す
	if _, accepted := errors.AsType[*gogithub.AcceptedError](err); accepted {
		return nil
	}
	return wrap("update codeql default setup", err)
}

// toggleFunc enables or disables one feature of owner/repo.
type toggleFunc func(ctx context.Context, owner, repo string) (*gogithub.Response, error)

// toggle calls enable or disable. enabled が nil なら何もしない。
func toggle(ctx context.Context, owner, repo string, enabled *bool, enable, disable toggleFunc) error {
	if enabled == nil {
		return nil
	}
	f := disable
	if *enabled {
		f = enable
	}
	_, err := f(ctx, owner, repo)
	return err
}
