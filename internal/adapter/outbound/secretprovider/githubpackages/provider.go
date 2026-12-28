// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package githubpackages

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"regexp"
	"time"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	userURL          = "https://api.github.com/user"
	requestTimeout   = 30 * time.Second
	maxResponseBytes = 256 << 10
	maxHeaderBytes   = 32 << 10
)

// Provider validates a package token and checks its GitHub account.
type Provider struct {
	//nolint:forbidigo // New limits each request to 30 seconds, and it makes no retry.
	client http.Client
	now    func() time.Time
}

var _ secrets.Provider = (*Provider)(nil)

// New prepares a provider. A nil client uses the bounded GitHub transport.
// A supplied client may inject a transport for tests.
//
//nolint:forbidigo // The client sets the 30-second request limit.
func New(client *http.Client, now func() time.Time) *Provider {
	bounded := *cmp.Or(client, new(http.Client))

	transport, ok := bounded.Transport.(*http.Transport)
	if bounded.Transport == nil || ok {
		if transport == nil {
			transport = new(http.Transport)
		} else {
			transport = transport.Clone()
		}

		if transport.TLSClientConfig == nil {
			transport.TLSClientConfig = new(tls.Config)
		}

		config := transport.TLSClientConfig
		config.MinVersion = max(config.MinVersion, tls.VersionTLS12)
		config.InsecureSkipVerify = false
		transport.MaxResponseHeaderBytes = maxHeaderBytes
		transport.Proxy = nil
		bounded.Transport = transport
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

// tokenFormat matches the classic token format used by the github-pat scan.
var tokenFormat = regexp.MustCompile(`^ghp_[A-Za-z0-9]{36,251}$`)

// Clean refuses anything but a classic token, by its format.
func (*Provider) Clean(value port.SecretValue) (port.SecretResult, error) {
	var result port.SecretResult

	raw := value.Reveal()
	defer clear(raw)

	token := bytes.TrimSpace(raw)
	if !tokenFormat.Match(token) {
		return result, invalidToken()
	}

	result.Value = port.NewSecretValue(token)

	return result, nil
}

// Check asks GitHub to confirm the token's account, scope and expiration.
func (p *Provider) Check(
	ctx context.Context, _ string, value port.SecretValue,
) (port.SecretAccount, error) {
	var none port.SecretAccount

	raw := value.Reveal()
	defer clear(raw)

	if !tokenFormat.Match(raw) {
		return none, invalidToken()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, userURL, http.NoBody)
	if err != nil {
		return none, errCode(secret.Internal, "could not prepare the token check")
	}

	req.Header.Set("Authorization", "Bearer "+string(raw))
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-Github-Api-Version", "2022-11-28")

	res, err := p.client.Do(req)
	if err != nil {
		return none, callFailure(ctx, secret.CheckFailed)
	}

	defer func() { _ = res.Body.Close() }()

	switch res.StatusCode {
	case http.StatusOK:
		return readAccount(ctx, res, p.now())
	case http.StatusUnauthorized:
		return none, errCode(secret.ValueRefused, "GitHub refused the token")
	default:
		return none, callFailure(ctx, secret.CheckFailed)
	}
}

func invalidToken() error {
	return errCode(secret.ValueInvalid, "this isn't a classic GitHub token")
}

func errCode(code secret.Code, detail string) error {
	return &secret.Error{Code: code, Detail: detail}
}

func callFailure(ctx context.Context, code secret.Code) error {
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return errCode(secret.Cancelled, "")
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return errCode(secret.Timeout, "")
	default:
		return errCode(code, "")
	}
}
