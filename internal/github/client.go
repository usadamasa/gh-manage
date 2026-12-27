// Package github is the only place that talks to the GitHub REST API.
//
// 呼び出しは go-github のメソッドを使う。rules と repository の読み書きは go-github の型が知らないキーを落とし、
// Dependabot の runner の設定は go-github にメソッドが無いので、Client.do で送受信する。
package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/cli/go-gh/v2/pkg/auth"
	gogithub "github.com/google/go-github/v93/github"
)

const host = "github.com"

// Options configures a Client. Zero values select the defaults.
type Options struct {
	// Token is the API token. 空なら GH_TOKEN (GITHUB_TOKEN) → gh の設定 → `gh auth token` の順で探す。
	Token string
	// Transport replaces the HTTP transport (tests inject a fake here).
	Transport http.RoundTripper
}

// Client reads and writes repository settings through the REST API.
type Client struct {
	api  *gogithub.Client
	rate *rateTransport
}

// New creates a Client.
func New(opts Options) (*Client, error) {
	token := opts.Token
	if token == "" {
		token, _ = auth.TokenForHost(host)
	}
	if token == "" {
		return nil, errors.New("GitHub の token が無い: GH_TOKEN を設定するか `gh auth login` する")
	}
	base := opts.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	rate := &rateTransport{base: base}
	api, err := gogithub.NewClient(gogithub.WithAuthToken(token), gogithub.WithTransport(rate))
	if err != nil {
		return nil, fmt.Errorf("create REST client: %w", err)
	}
	return &Client{api: api, rate: rate}, nil
}

// RateLimitRemaining returns X-RateLimit-Remaining of the last response, or "" before any request.
func (c *Client) RateLimitRemaining() string {
	return c.rate.get()
}

// rateTransport records X-RateLimit-Remaining of every response.
type rateTransport struct {
	base      http.RoundTripper
	mu        sync.Mutex
	remaining string
}

func (t *rateTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, err //nolint:wrapcheck // transport のエラーはそのまま返す
	}
	if v := resp.Header.Get("X-RateLimit-Remaining"); v != "" {
		t.mu.Lock()
		t.remaining = v
		t.mu.Unlock()
	}
	return resp, nil
}

func (t *rateTransport) get() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.remaining
}

// do sends body as JSON (nil means no body) and decodes the response into out (nil means ignore it).
func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	req, err := c.api.NewRequest(ctx, method, path, body)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	if _, err := c.api.Do(req, out); err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	return nil
}

// wrap names the operation that failed. err が nil なら nil を返す。
func wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", op, err)
}

func isNotFound(err error) bool {
	var respErr *gogithub.ErrorResponse
	return errors.As(err, &respErr) && respErr.Response.StatusCode == http.StatusNotFound
}

func repoPath(owner, repo string) string {
	return "repos/" + owner + "/" + repo
}
