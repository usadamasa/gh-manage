package github

import (
	"context"
	"errors"
	"net/http"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/usadamasa/gh-manage/internal/config"
)

// featureStatus is an entry of security_and_analysis in the repository object.
type featureStatus struct {
	Status string `json:"status"`
}

func (f *featureStatus) enabled() *bool {
	if f == nil {
		return nil
	}
	return new(f.Status == "enabled")
}

func newFeatureStatus(enabled *bool) *featureStatus {
	switch {
	case enabled == nil:
		return nil
	case *enabled:
		return &featureStatus{Status: "enabled"}
	default:
		return &featureStatus{Status: "disabled"}
	}
}

// securityAndAnalysis is the part of security_and_analysis that gh-manage manages. private では null が返る。
type securityAndAnalysis struct {
	SecretScanning               *featureStatus `json:"secret_scanning,omitempty"`
	SecretScanningPushProtection *featureStatus `json:"secret_scanning_push_protection,omitempty"`
}

// readSecurity fills the security features that have their own endpoints. secret scanning は readRepository が入れる。
// private では使えない設定の GET が 403 / 404 になるので読まない (権限不足の 403 と混ざらないようにする)。
func (c *Client) readSecurity(ctx context.Context, prefix string, s *config.Settings) error {
	var err error
	if s.Security.DependabotAlerts, err = c.readDependabotAlerts(ctx, prefix); err != nil {
		return err
	}
	if s.Security.DependabotSecurityUpdates, err = c.readEnabled(ctx, prefix+"/automated-security-fixes"); isNotFound(err) {
		s.Security.DependabotSecurityUpdates = new(false)
	} else if err != nil {
		return err
	}
	if v := s.Repository.Visibility; v != nil && *v == "private" {
		return nil
	}
	if s.Security.PrivateVulnerabilityReporting, err = c.readEnabled(ctx, prefix+"/private-vulnerability-reporting"); err != nil {
		return err
	}
	s.Security.CodeQLDefaultSetup, err = c.readCodeQLDefaultSetup(ctx, prefix)
	return err
}

// readDependabotAlerts reads the status code: 204 が有効、404 が無効。
func (c *Client) readDependabotAlerts(ctx context.Context, prefix string) (*bool, error) {
	path := prefix + "/vulnerability-alerts"
	err := c.getPages(ctx, path, func([]byte) error { return nil })
	if isNotFound(err) {
		return new(false), nil
	}
	if err != nil {
		return nil, err
	}
	return new(true), nil
}

func (c *Client) readEnabled(ctx context.Context, path string) (*bool, error) {
	var out struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.getJSON(ctx, path, &out); err != nil {
		return nil, err
	}
	return &out.Enabled, nil
}

// readCodeQLDefaultSetup returns nil when the repository has no language that CodeQL can analyze.
// 未設定のときの languages は、有効にしたら対象になる言語を表す。
func (c *Client) readCodeQLDefaultSetup(ctx context.Context, prefix string) (*bool, error) {
	var out struct {
		State     string   `json:"state"`
		Languages []string `json:"languages"`
	}
	if err := c.getJSON(ctx, prefix+"/code-scanning/default-setup", &out); err != nil {
		return nil, err
	}
	configured := out.State == "configured"
	if !configured && len(out.Languages) == 0 {
		return nil, nil //nolint:nilnil // nil は「このリポジトリでは使えない」を表す値
	}
	return &configured, nil
}

func isNotFound(err error) bool {
	var httpErr *api.HTTPError
	return errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound
}

// UpdateSecurity writes the non-nil fields of sec.
// security updates は alerts が有効なことを前提にするので後に書く。
// CodeQL は検証の workflow が走って失敗しうるので、ほかの設定を書き終えてから最後に書く。
func (c *Client) UpdateSecurity(ctx context.Context, owner, repo string, sec config.Security) error {
	prefix := "repos/" + owner + "/" + repo
	if err := c.toggle(ctx, prefix+"/vulnerability-alerts", sec.DependabotAlerts); err != nil {
		return err
	}
	if err := c.toggle(ctx, prefix+"/automated-security-fixes", sec.DependabotSecurityUpdates); err != nil {
		return err
	}
	if sec.SecretScanning != nil || sec.SecretScanningPushProtection != nil {
		fields := map[string]any{"security_and_analysis": securityAndAnalysis{
			SecretScanning:               newFeatureStatus(sec.SecretScanning),
			SecretScanningPushProtection: newFeatureStatus(sec.SecretScanningPushProtection),
		}}
		if err := c.UpdateRepository(ctx, owner, repo, fields); err != nil {
			return err
		}
	}
	if err := c.toggle(ctx, prefix+"/private-vulnerability-reporting", sec.PrivateVulnerabilityReporting); err != nil {
		return err
	}
	if sec.CodeQLDefaultSetup == nil {
		return nil
	}
	state := "not-configured"
	if *sec.CodeQLDefaultSetup {
		state = "configured"
	}
	return c.send(ctx, http.MethodPatch, prefix+"/code-scanning/default-setup", map[string]string{"state": state})
}

// toggle enables the feature at path with PUT or disables it with DELETE. nil なら何もしない。
func (c *Client) toggle(ctx context.Context, path string, enabled *bool) error {
	if enabled == nil {
		return nil
	}
	method := http.MethodDelete
	if *enabled {
		method = http.MethodPut
	}
	return c.send(ctx, method, path, nil)
}
