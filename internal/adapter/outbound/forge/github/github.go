// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package github asks GitHub for tokens of a GitHub App, and finds or opens pull requests. Every error of a
// call is a *forge.Error, unless the caller's context has ended. It caches nothing and tries no request again.
// GitHub's answers are read as its published API description, version 1.1.4, has them. Nobody has recorded answers
// for a real App yet.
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
	host      = "api.github.com"
	address   = "https://" + host
	callLimit = 30 * time.Second // For both requests together.
	maxAnswer = 4 << 20          // A list of pulls has their texts, of up to 65,536 characters each.
	// A statement starts a minute in the past, for a forge whose clock is behind, and lasts less than ten.
	backdated, lifetime = 60, 9 * 60 // Seconds.
	maxMessage          = 200
)

// GitHub's names, as OWNER/NAME. Neither part can change the path of a request.
var namePattern = regexp.MustCompile(`^[\w.-]*[\w-][\w.-]*/[\w.-]*[\w-][\w.-]*$`)

// Token is an installation token.
type Token struct {
	Value     secret.Bytes
	ExpiresAt time.Time
	AppSlug   string // Names the App's own pull requests.
}

// Client calls GitHub.
type Client struct {
	do func(*http.Request) (*http.Response, error)
}

// New returns a client of GitHub.
func New() *Client { return newClient(nil) }

func newClient(transport http.RoundTripper) *Client {
	client := faults.NewHTTPClient(transport, callLimit)
	// A redirect could take the statement to another host.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	return &Client{do: client.Do}
}

// Token asks for a token for this repository alone, with these permissions alone, such as {"contents": "write"}.
// It sets its own limit, so it can't run inside faults.Call or faults.Retry.
func (c *Client) Token(
	ctx context.Context, app forge.App, repo forge.Repository, permissions map[string]string,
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

	// Both answers go into one map. GitHub's names aren't Go's, which tags on a struct would need.
	got := map[string]any{}

	err = faults.Call(ctx, faults.Options{
		Operation: "forge.github.token", Subject: host, Limit: callLimit, Tries: 1,
	}, func(ctx context.Context) error {
		path := "/repos/" + repo.Owner + "/" + repo.Name + "/installation"

		err := c.send(ctx, http.MethodGet, path, statement, nil, &got, nil)
		if err != nil {
			return err
		}

		id, _ := got["id"].(float64)
		path = "/app/installations/" + strconv.FormatInt(int64(id), 10) + "/access_tokens"

		only := map[string]any{"repositories": []string{repo.Name}, "permissions": permissions}
		wanted, err := json.Marshal(only)

		// Strings always marshal.
		return cmp.Or(err, c.send(ctx, http.MethodPost, path, statement, wanted, &got, nil))
	})

	slug, _ := got["app_slug"].(string)
	token, _ := got["token"].(string)
	expiry, _ := got["expires_at"].(string)
	expires, noExpiry := time.Parse(time.RFC3339, expiry)

	switch {
	case err != nil:
		// A caller that gave up gets its own reason.
		return Token{}, errors.Join(cmp.Or(ctx.Err(), err))
	case token == "" || noExpiry != nil || slug == "":
		return Token{}, &forge.Error{Kind: forge.Unavailable}
	}

	return Token{secret.NewBytes([]byte(token)), expires, slug}, nil
}

// sign makes the App's statement.
func sign(app forge.App) (string, error) {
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

	compact, err := signed.CompactSerialize()

	return compact, errors.Join(err)
}

// send sends one request, and decodes a good answer into out. No error of net/http and no body goes into the
// result, because either can have the statement or a token. A status in own means what own says, and only then
// does the error have GitHub's message.
func (c *Client) send(
	ctx context.Context, method, path, bearer string, body []byte, out any, own map[int]forge.Kind,
) error {
	want := map[string]int{http.MethodGet: http.StatusOK, http.MethodPost: http.StatusCreated}[method]
	unavailable := &forge.Error{Kind: forge.Unavailable, NotBefore: time.Now().Add(time.Minute)}

	req, err := http.NewRequestWithContext(ctx, method, address+path, bytes.NewReader(body))
	if err != nil {
		return &forge.Error{Kind: forge.Invalid}
	}

	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-Github-Api-Version", "2022-11-28")

	res, err := c.do(req)
	if err != nil {
		return unavailable
	}

	defer func() { _ = res.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))

	switch {
	case res.StatusCode != want:
		failure := refusal(res, data)
		if kind, ok := own[res.StatusCode]; ok && failure.Kind == forge.Refused {
			var said map[string]any

			_ = json.Unmarshal(data, &said)
			text, _ := said["message"].(string)
			// An answer can repeat what was sent.
			text = strings.ReplaceAll(text, bearer, "[secret]")
			failure.Kind, failure.Message = kind, text[:min(len(text), maxMessage)]
		}

		return failure
	case err != nil || len(data) > maxAnswer || json.Unmarshal(data, out) != nil:
		return unavailable
	}

	return nil
}

// refusal tells apart the answers that aren't good ones. GitHub's message only helps with that.
func refusal(res *http.Response, data []byte) *forge.Error {
	status, failure := res.StatusCode, &forge.Error{Kind: forge.Refused}

	switch {
	case status >= http.StatusInternalServerError || status < http.StatusMultipleChoices:
		failure.Kind, failure.NotBefore = forge.Unavailable, time.Now().Add(time.Minute)
	case status < http.StatusBadRequest:
		failure.Kind = forge.Moved
	// GitHub says which 403 is a limit, of either of its two kinds.
	case status == http.StatusTooManyRequests ||
		status == http.StatusForbidden && strings.Contains(string(data), "rate limit"):
		failure.Kind, failure.NotBefore = forge.NotBefore, allowedAgain(res.Header)
	// For an App ID that doesn't exist, GitHub says 404 with this message.
	case status == http.StatusUnauthorized || strings.Contains(string(data), "Integration not found"):
		failure.Kind = forge.KeyRefused
	}

	return failure
}

// allowedAgain is when GitHub takes the next call after a limit: after Retry-After, or else when the calls of the
// hour start over, if none is left, or else in a minute.
func allowedAgain(header http.Header) time.Time {
	seconds, err := strconv.Atoi(header.Get("Retry-After"))
	if err == nil {
		return time.Now().Add(time.Duration(seconds) * time.Second)
	}

	reset, err := strconv.ParseInt(header.Get("X-Ratelimit-Reset"), 10, 64)
	if err == nil && header.Get("X-Ratelimit-Remaining") == "0" {
		return time.Unix(reset, 0)
	}

	return time.Now().Add(time.Minute)
}
