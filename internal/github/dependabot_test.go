package github

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// TestReadDependabotRunner は 2026-12 の実 API の応答を使う。
func TestReadDependabotRunner(t *testing.T) {
	tests := []struct {
		name     string
		response fakeResponse
		want     string
		wantErr  string
	}{
		{name: "standard", response: fakeResponse{body: `{"runner_type":"standard","runner_labels":[],"runner_group":null}`}, want: "standard"},
		{name: "labeled はラベルを返す", response: fakeResponse{body: `{"runner_type":"labeled","runner_labels":["dependabot"],"runner_group":null}`}, want: "dependabot"},
		{name: "labeled なのにラベルが無ければエラー", response: fakeResponse{body: `{"runner_type":"labeled","runner_labels":[],"runner_group":null}`}, wantErr: "runner_labels"},
		{name: "権限が足りなければエラー", response: fakeResponse{status: http.StatusForbidden, body: `{"message":"Resource not accessible by personal access token"}`}, wantErr: "dependabot/runner-settings"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := newTestClient(t, map[string]fakeResponse{"GET repos/o/r/dependabot/runner-settings": tt.response})
			got, err := c.readDependabotRunner(context.Background(), "o", "r")
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("readDependabotRunner() error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("readDependabotRunner() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("readDependabotRunner() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSetDependabotRunner(t *testing.T) {
	tests := []struct {
		name   string
		runner string
		want   string
	}{
		{name: "standard は runner_type だけを送る", runner: "standard", want: `PUT repos/o/r/dependabot/runner-settings {"runner_type":"standard"}`},
		{name: "それ以外は runner のラベル", runner: "my-runner", want: `PUT repos/o/r/dependabot/runner-settings {"runner_labels":["my-runner"],"runner_type":"labeled"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, ft := newTestClient(t, map[string]fakeResponse{"PUT repos/o/r/dependabot/runner-settings": {body: `{}`}})
			if err := c.SetDependabotRunner(context.Background(), "o", "r", tt.runner); err != nil {
				t.Fatalf("SetDependabotRunner() error = %v", err)
			}
			if want := []string{tt.want}; !reflect.DeepEqual(ft.calls, want) {
				t.Errorf("calls = %q, want %q", ft.calls, want)
			}
		})
	}
}
