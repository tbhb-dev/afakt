// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package githubapp

import (
	"cmp"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	appURL           = "https://api.github.com/app"
	requestTimeout   = 30 * time.Second
	maxResponseBytes = 256 << 10
)

type Provider struct {
	client http.Client
	now    func() time.Time
}

var _ port.SecretProvider = (*Provider)(nil)

// New prepares a provider. A nil client uses the bounded GitHub transport.
// A supplied client may inject a transport for tests.
func New(client *http.Client, now func() time.Time) *Provider {
	bounded := *cmp.Or(client, new(http.Client))
	if bounded.Transport == nil {
		bounded.Transport = &http.Transport{
			TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
			MaxResponseHeaderBytes: 32 << 10,
		}
	}
	if bounded.Timeout <= 0 || bounded.Timeout > requestTimeout {
		bounded.Timeout = requestTimeout
	}

	bounded.Jar = nil
	bounded.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	}

	if now == nil {
		now = time.Now
	}
	return &Provider{client: bounded, now: now}
}

// Create reads a single private-key file and validates it locally.
func (*Provider) Create(
	ctx context.Context, _ string, person port.SecretPerson, options port.SecretOptions,
) (port.SecretResult, error) {
	var result port.SecretResult
	if !validClientID(options.ClientID) {
		return result, errCode(port.SecretValueInvalid, "client ID is invalid")
	}

	key, err := person.Ask(ctx, port.SecretQuestion{
		Prompt: "GitHub App private key", Hidden: true, File: true,
	})
	if err != nil {
		return result, callFailure(ctx, port.SecretInternal)
	}

	result.Value, err = Encode(options.ClientID, key)
	return result, err //nolint:wrapcheck // Encode returns a safe coded error.
}

// Check asks GitHub which App the stored private key authenticates.
func (p *Provider) Check(
	ctx context.Context, _ string, value port.SecretValue,
) (port.SecretAccount, error) {
	var none port.SecretAccount
	started := p.now()
	token, clientID, err := Sign(value, started)
	if err != nil {
		return none, err //nolint:wrapcheck // Sign returns a safe coded error.
	}

	raw := token.Reveal()
	defer clear(raw)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, appURL, http.NoBody)
	if err != nil {
		return none, errCode(port.SecretInternal, "could not prepare App check")
	}
	req.Header.Set("Authorization", "Bearer "+string(raw))
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	res, err := p.client.Do(req)
	if err != nil {
		return none, callFailure(ctx, port.SecretCheckFailed)
	}
	defer res.Body.Close()

	switch res.StatusCode {
	case http.StatusOK:
		return readAccount(ctx, res.Body, clientID)
	case http.StatusUnauthorized:
		// A clock error can cause GitHub to reject an otherwise valid key.
		date, err := http.ParseTime(res.Header.Get("Date"))
		if err != nil || date.Before(started.Add(-clockSkew)) ||
			date.After(p.now().Add(clockSkew)) {
			return none, errCode(port.SecretCheckFailed, "could not verify clock against GitHub")
		}
		fallthrough
	case http.StatusNotFound:
		return none, errCode(port.SecretValueRefused, "GitHub refused the App key")
	default:
		return none, callFailure(ctx, port.SecretCheckFailed)
	}
}

func readAccount(ctx context.Context, body io.Reader, clientID string) (port.SecretAccount, error) {
	var none port.SecretAccount
	data, err := io.ReadAll(io.LimitReader(body, maxResponseBytes+1))
	defer clear(data)
	if err != nil || len(data) > maxResponseBytes {
		return none, callFailure(ctx, port.SecretCheckFailed)
	}

	var app struct {
		ClientID string `json:"client_id"` //nolint:tagliatelle // GitHub API.
		Name     string `json:"name"`
	}
	// GitHub's full App object contains other fields that we do not use.
	if json.Unmarshal(data, &app) != nil || app.ClientID == "" || strings.TrimSpace(app.Name) == "" {
		return none, errCode(port.SecretCheckFailed, "GitHub returned an invalid App")
	}
	if app.ClientID != clientID {
		return none, errCode(port.SecretValueInvalid, "key belongs to a different App")
	}
	return port.SecretAccount{ClientID: clientID, Name: app.Name}, nil
}

func callFailure(ctx context.Context, code port.SecretCode) error {
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return errCode(port.SecretCancelled, "")
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return errCode(port.SecretTimeout, "")
	default:
		return errCode(code, "")
	}
}
