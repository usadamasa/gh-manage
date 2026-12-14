package github

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"iter"

	gogithub "github.com/google/go-github/v93/github"
	"golang.org/x/crypto/nacl/box"
)

// SecretStore is where a repository secret lives.
type SecretStore string

// Secret stores.
const (
	SecretsActions    SecretStore = "actions"
	SecretsDependabot SecretStore = "dependabot"
)

// secretsAPI is what the Actions and the Dependabot secrets have in common.
type secretsAPI interface {
	GetRepoPublicKey(ctx context.Context, owner, repo string) (*gogithub.PublicKey, *gogithub.Response, error)
	ListRepoSecretsIter(ctx context.Context, owner, repo string, opts *gogithub.ListOptions) iter.Seq2[*gogithub.Secret, error]
	CreateOrUpdateRepoSecret(ctx context.Context, owner, repo, name string, body gogithub.SecretRequest) (*gogithub.Response, error)
	DeleteRepoSecret(ctx context.Context, owner, repo, name string) (*gogithub.Response, error)
}

func (c *Client) secrets(store SecretStore) (secretsAPI, error) {
	switch store {
	case SecretsActions:
		return c.api.Actions, nil
	case SecretsDependabot:
		return c.api.Dependabot, nil
	default:
		return nil, fmt.Errorf("unknown secret store %q", store)
	}
}

// PutSecret seals value with the repository's public key and creates or replaces the secret.
// 値は封緘してから送り、エラーにも載せない。
func (c *Client) PutSecret(ctx context.Context, owner, repo string, store SecretStore, name, value string) error {
	api, err := c.secrets(store)
	if err != nil {
		return err
	}
	key, _, err := api.GetRepoPublicKey(ctx, owner, repo)
	if err != nil {
		return wrap(fmt.Sprintf("get %s public key", store), err)
	}
	sealed, err := seal(key.GetKey(), value)
	if err != nil {
		return fmt.Errorf("%s/%s: secret %s: %w", owner, repo, name, err)
	}
	_, err = api.CreateOrUpdateRepoSecret(ctx, owner, repo, name, gogithub.SecretRequest{KeyID: key.GetKeyID(), EncryptedValue: sealed})
	return wrap(fmt.Sprintf("put %s secret %s", store, name), err)
}

// DeleteSecret deletes the secret called name.
func (c *Client) DeleteSecret(ctx context.Context, owner, repo string, store SecretStore, name string) error {
	api, err := c.secrets(store)
	if err != nil {
		return err
	}
	_, err = api.DeleteRepoSecret(ctx, owner, repo, name)
	return wrap(fmt.Sprintf("delete %s secret %s", store, name), err)
}

// seal encrypts value for the base64 Curve25519 public key, as the secrets API requires (libsodium sealed box).
func seal(publicKey, value string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil {
		return "", fmt.Errorf("decode public key: %w", err)
	}
	var pub [32]byte
	if len(raw) != len(pub) {
		return "", fmt.Errorf("public key is %d bytes, want %d", len(raw), len(pub))
	}
	copy(pub[:], raw)
	sealed, err := box.SealAnonymous(nil, []byte(value), &pub, rand.Reader)
	if err != nil {
		return "", fmt.Errorf("seal: %w", err)
	}
	return base64.StdEncoding.EncodeToString(sealed), nil
}
