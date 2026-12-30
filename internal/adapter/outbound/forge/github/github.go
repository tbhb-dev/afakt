// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package github asks GitHub for tokens of a GitHub App. Every error of a call is a *forge.Error, unless the
// caller's context has ended. It caches nothing and tries nothing again. GitHub's answers are read as its published
// API description, version 1.1.4, has them. Nobody has recorded real ones yet.
package github

import (
	"bytes"
	"cmp"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"

	"go.tbhb.dev/afakt/internal/domain/forge"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/faults"
)

const (
	address   = "https://api.github.com"
	callLimit = 30 * time.Second // For both requests together.
	maxAnswer = 256 << 10
	// A statement starts a minute in the past, for a forge whose clock is behind, and lasts less than ten.
	backdated, lifetime = 60, 9 * 60 // Seconds.
)

// GitHub's names, as OWNER/NAME. Neither part can change the path of a request.
var namePattern = regexp.MustCompile(`^[\w.-]*[\w-][\w.-]*/[\w.-]*[\w-][\w.-]*$`)

// App is a GitHub App with its private key, in PEM as PKCS #1 or PKCS #8.
type App struct {
	ID  int64
	Key secret.Bytes
}

// Repository is the one repository that a token is for.
type Repository struct{ Owner, Name string }

// Token is an installation token.
type Token struct {
	Value     secret.Bytes
	ExpiresAt time.Time
	AppSlug   string // Names the App's own pull requests.
}

// Client asks GitHub for tokens.
type Client struct{ client *http.Client } //nolint:forbidigo // newClient gets it from faults.NewHTTPClient.

// New returns a client of GitHub.
func New() *Client { return newClient(nil) }

func newClient(transport http.RoundTripper) *Client {
	client := faults.NewHTTPClient(transport, callLimit)
	// A redirect could take the statement to another host.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	return &Client{client: client}
}

// Token asks for a token for this repository alone, with these permissions alone, such as {"contents": "write"}.
func (c *Client) Token(
	ctx context.Context, app App, repo Repository, permissions map[string]string,
) (Token, error) {
	// Without a repository or permissions, GitHub gives a token for everything that the App has.
	if app.ID <= 0 || len(permissions) == 0 || !namePattern.MatchString(repo.Owner+"/"+repo.Name) {
		return Token{}, &forge.Error{Kind: forge.Invalid}
	}

	statement, err := sign(app)
	if err != nil {
		// The cause is dropped, so nothing of the key gets into the error.
		return Token{}, &forge.Error{Kind: forge.KeyRefused}
	}

	// Both answers go into one value. The second one has neither of the first one's fields.
	var got struct {
		ID        int64     `json:"id"`
		AppSlug   string    `json:"app_slug"` //nolint:tagliatelle // GitHub's API gives the field this name.
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"` //nolint:tagliatelle // GitHub's API gives the field this name.
	}

	err = faults.Call(ctx, faults.Options{
		Operation: "forge.github.token", Subject: "api.github.com", Limit: callLimit, Tries: 1,
	}, func(ctx context.Context) error {
		path := "/repos/" + repo.Owner + "/" + repo.Name + "/installation"

		err := c.send(ctx, http.MethodGet, path, statement, nil, &got)
		if err != nil {
			return err
		}

		path = "/app/installations/" + strconv.FormatInt(got.ID, 10) + "/access_tokens"

		only := map[string]any{"repositories": []string{repo.Name}, "permissions": permissions}
		wanted, err := json.Marshal(only)

		// Strings always marshal.
		return cmp.Or(err, c.send(ctx, http.MethodPost, path, statement, wanted, &got))
	})

	switch {
	case err != nil:
		// A caller that gave up gets its own reason.
		return Token{}, errors.Join(cmp.Or(ctx.Err(), err))
	case got.Token == "" || got.ExpiresAt.IsZero() || got.AppSlug == "":
		return Token{}, &forge.Error{Kind: forge.Unavailable}
	}

	return Token{secret.NewBytes([]byte(got.Token)), got.ExpiresAt, got.AppSlug}, nil
}

// sign makes the App's statement.
func sign(app App) (string, error) {
	block, _ := pem.Decode(app.Key.Reveal())
	if block == nil {
		return "", errors.ErrUnsupported
	}

	var key any

	key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		key, err = x509.ParsePKCS8PrivateKey(block.Bytes)
	}

	if err != nil {
		return "", errors.ErrUnsupported
	}

	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		return "", errors.ErrUnsupported
	}

	issued, issuer := time.Now().Unix()-backdated, strconv.FormatInt(app.ID, 10)
	claim := map[string]any{"iat": issued, "exp": issued + lifetime, "iss": issuer}
	claims, noClaims := json.Marshal(claim)

	signed, err := signer.Sign(claims)
	if err != nil || noClaims != nil {
		return "", errors.ErrUnsupported
	}

	return signed.CompactSerialize() //nolint:wrapcheck // The caller drops the cause.
}

// send sends one request, and decodes a good answer into out. No error of net/http and no body goes into the
// result, because either can have the statement or a token.
func (c *Client) send(ctx context.Context, method, path, jwt string, body []byte, out any) error {
	want := map[string]int{http.MethodGet: http.StatusOK, http.MethodPost: http.StatusCreated}[method]
	unavailable := &forge.Error{Kind: forge.Unavailable, NotBefore: time.Now().Add(time.Minute)}

	req, err := http.NewRequestWithContext(ctx, method, address+path, bytes.NewReader(body))
	if err != nil {
		return &forge.Error{Kind: forge.Invalid}
	}

	req.Header.Set("Authorization", "Bearer "+jwt)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-Github-Api-Version", "2022-11-28")

	res, err := c.client.Do(req)
	if err != nil {
		return unavailable
	}

	defer func() { _ = res.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))

	switch {
	case res.StatusCode != want:
		return refusal(res.StatusCode, data)
	case err != nil || len(data) > maxAnswer || json.Unmarshal(data, out) != nil:
		return unavailable
	}

	return nil
}

// refusal tells apart the answers that aren't good ones. GitHub's message only helps with that, and doesn't
// get into the error.
func refusal(status int, data []byte) error {
	failure := &forge.Error{Kind: forge.Refused}

	switch {
	case status >= http.StatusInternalServerError || status < http.StatusMultipleChoices:
		failure.Kind, failure.NotBefore = forge.Unavailable, time.Now().Add(time.Minute)
	case status < http.StatusBadRequest:
		failure.Kind = forge.Moved
	// GitHub says which 403 is a limit, of either of its two kinds.
	case status == http.StatusTooManyRequests ||
		status == http.StatusForbidden && strings.Contains(string(data), "rate limit"):
		failure.Kind, failure.NotBefore = forge.NotBefore, time.Now().Add(time.Minute)
	// For an App ID that doesn't exist, GitHub says 404 with this message.
	case status == http.StatusUnauthorized || strings.Contains(string(data), "Integration not found"):
		failure.Kind = forge.KeyRefused
	}

	return failure
}
