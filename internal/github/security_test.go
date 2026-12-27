package github

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/usadamasa/gh-manage/internal/config"
)

// emptyRepo answers everything FetchSettings reads except the repository itself and its security settings.
func emptyRepo() map[string]fakeResponse {
	return map[string]fakeResponse{
		"GET repos/o/r/rulesets?per_page=100":           {body: `[]`},
		"GET repos/o/r/actions/policies?per_page=100":   {body: `{"policies":[]}`},
		"GET repos/o/r/actions/variables?per_page=30":   {body: `{"variables":[]}`},
		"GET repos/o/r/actions/secrets?per_page=100":    {body: `{"secrets":[]}`},
		"GET repos/o/r/dependabot/secrets?per_page=100": {body: `{"secrets":[]}`},
		"GET repos/o/r/labels?per_page=100":             {body: `[]`},
		"GET repos/o/r/dependabot/runner-settings":      {body: `{"runner_type":"standard","runner_labels":[],"runner_group":null}`},
	}
}

// TestFetchSettings_Security は 2026-12 の実 API の応答を使う。
func TestFetchSettings_Security(t *testing.T) {
	forbidden := fakeResponse{status: http.StatusForbidden, body: `{"message":"Resource not accessible by personal access token"}`}
	public := map[string]fakeResponse{
		"GET repos/o/r": {body: `{"visibility":"public","security_and_analysis":{
			"secret_scanning":{"status":"enabled"},"secret_scanning_push_protection":{"status":"disabled"}}}`},
		"GET repos/o/r/private-vulnerability-reporting": {body: `{"enabled":true}`},
		"GET repos/o/r/vulnerability-alerts":            {status: http.StatusNoContent},
		"GET repos/o/r/automated-security-fixes":        {body: `{"enabled":false,"paused":false}`},
		"GET repos/o/r/code-scanning/default-setup":     {body: `{"state":"configured","languages":["actions","go"]}`},
	}
	tests := []struct {
		name      string
		responses map[string]fakeResponse
		want      config.Security
		wantErr   string
	}{
		{
			name: "public",
			want: config.Security{
				SecretScanning: new(true), SecretScanningPushProtection: new(false), PrivateVulnerabilityReporting: new(true),
				DependabotAlerts: new(true), DependabotSecurityUpdates: new(false), CodeQLDefaultSetup: new(true),
			},
		},
		{
			name: "Dependabot alerts が無効なら 404、CodeQL は言語があれば false",
			responses: map[string]fakeResponse{
				"GET repos/o/r/vulnerability-alerts":        {status: http.StatusNotFound, body: `{"message":"Vulnerability alerts are disabled."}`},
				"GET repos/o/r/automated-security-fixes":    {status: http.StatusNotFound, body: `{"message":"Not Found"}`},
				"GET repos/o/r/code-scanning/default-setup": {body: `{"state":"not-configured","languages":["actions","rust"]}`},
			},
			want: config.Security{
				SecretScanning: new(true), SecretScanningPushProtection: new(false), PrivateVulnerabilityReporting: new(true),
				DependabotAlerts: new(false), DependabotSecurityUpdates: new(false), CodeQLDefaultSetup: new(false),
			},
		},
		{
			name: "CodeQL の対象の言語が無ければ nil",
			responses: map[string]fakeResponse{
				"GET repos/o/r/code-scanning/default-setup": {body: `{"state":"not-configured","languages":[]}`},
			},
			want: config.Security{
				SecretScanning: new(true), SecretScanningPushProtection: new(false), PrivateVulnerabilityReporting: new(true),
				DependabotAlerts: new(true), DependabotSecurityUpdates: new(false),
			},
		},
		{
			name: "private は公開リポジトリ専用の設定を読まない",
			responses: map[string]fakeResponse{
				"GET repos/o/r": {body: `{"visibility":"private","security_and_analysis":null}`},
				"GET repos/o/r/private-vulnerability-reporting": {status: http.StatusNotFound, body: `{"message":"Not Found"}`},
				"GET repos/o/r/code-scanning/default-setup":     {status: http.StatusForbidden, body: `{"message":"Code scanning is not enabled for this repository."}`},
			},
			want: config.Security{DependabotAlerts: new(true), DependabotSecurityUpdates: new(false)},
		},
		{
			name:      "visibility が分からなければ public と同じく読む",
			responses: map[string]fakeResponse{"GET repos/o/r": {body: `{}`}},
			want: config.Security{
				PrivateVulnerabilityReporting: new(true), DependabotAlerts: new(true),
				DependabotSecurityUpdates: new(false), CodeQLDefaultSetup: new(true),
			},
		},
		{
			name:      "public で権限が足りなければエラー",
			responses: map[string]fakeResponse{"GET repos/o/r/code-scanning/default-setup": forbidden},
			wantErr:   "code-scanning/default-setup",
		},
		{
			name:      "Dependabot alerts の権限が足りなければ無効とみなさずエラー",
			responses: map[string]fakeResponse{"GET repos/o/r/vulnerability-alerts": forbidden},
			wantErr:   "vulnerability-alerts",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			responses := emptyRepo()
			maps.Copy(responses, public)
			maps.Copy(responses, tt.responses)
			c, _ := newTestClient(t, responses)
			got, err := c.FetchSettings(context.Background(), "o", "r")
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("FetchSettings() error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("FetchSettings() error = %v", err)
			}
			if !reflect.DeepEqual(got.Security, tt.want) {
				t.Errorf("Security =\n%s\nwant\n%s", asJSON(t, got.Security), asJSON(t, tt.want))
			}
		})
	}
}

// asJSON shows the values behind the pointers of s.
func asJSON(t *testing.T, s config.Security) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestUpdateSecurity(t *testing.T) {
	all := func(v bool) config.Security {
		return config.Security{
			SecretScanning: new(v), SecretScanningPushProtection: new(v), PrivateVulnerabilityReporting: new(v),
			DependabotAlerts: new(v), DependabotSecurityUpdates: new(v), CodeQLDefaultSetup: new(v),
		}
	}
	tests := []struct {
		name string
		sec  config.Security
		want []string
	}{
		{
			name: "有効にする。security updates は alerts の後、CodeQL は最後",
			sec:  all(true),
			want: []string{
				`PUT repos/o/r/vulnerability-alerts`,
				`PUT repos/o/r/automated-security-fixes`,
				`PATCH repos/o/r {"security_and_analysis":{"secret_scanning":{"status":"enabled"},"secret_scanning_push_protection":{"status":"enabled"}}}`,
				`PUT repos/o/r/private-vulnerability-reporting`,
				`PATCH repos/o/r/code-scanning/default-setup {"state":"configured"}`,
			},
		},
		{
			name: "無効にする",
			sec:  all(false),
			want: []string{
				`DELETE repos/o/r/vulnerability-alerts`,
				`DELETE repos/o/r/automated-security-fixes`,
				`PATCH repos/o/r {"security_and_analysis":{"secret_scanning":{"status":"disabled"},"secret_scanning_push_protection":{"status":"disabled"}}}`,
				`DELETE repos/o/r/private-vulnerability-reporting`,
				`PATCH repos/o/r/code-scanning/default-setup {"state":"not-configured"}`,
			},
		},
		{
			name: "nil のキーは書かない",
			sec:  config.Security{SecretScanningPushProtection: new(true)},
			want: []string{`PATCH repos/o/r {"security_and_analysis":{"secret_scanning_push_protection":{"status":"enabled"}}}`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			noContent := fakeResponse{status: http.StatusNoContent}
			c, ft := newTestClient(t, map[string]fakeResponse{
				"PATCH repos/o/r": {body: `{}`},
				"PUT repos/o/r/private-vulnerability-reporting":    noContent,
				"DELETE repos/o/r/private-vulnerability-reporting": noContent,
				"PUT repos/o/r/vulnerability-alerts":               noContent,
				"DELETE repos/o/r/vulnerability-alerts":            noContent,
				"PUT repos/o/r/automated-security-fixes":           noContent,
				"DELETE repos/o/r/automated-security-fixes":        noContent,
				"PATCH repos/o/r/code-scanning/default-setup":      {status: http.StatusAccepted, body: `{"run_id":1,"run_url":"x"}`},
			})
			if err := c.UpdateSecurity(context.Background(), "o", "r", tt.sec); err != nil {
				t.Fatalf("UpdateSecurity() error = %v", err)
			}
			if !reflect.DeepEqual(ft.calls, tt.want) {
				t.Errorf("calls =\n%q\nwant\n%q", ft.calls, tt.want)
			}
		})
	}
}
