// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package claudecode completes and checks a Claude Code OAuth token.
package claudecode

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/vendortool"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
)

const (
	// tokenPrefix is the documented start of Anthropic tokens and API keys.
	tokenPrefix   = "sk-ant-"
	oauthPrefix   = tokenPrefix + "oat"
	apiKeyPrefix  = tokenPrefix + "api"
	tokenLifetime = 365 * 24 * time.Hour
)

// The advice after a wrong paste. Each text is a constant, so it never has a part of the value.
const (
	damagedToken = "This Claude Code token looks incomplete or mixed with other text, so copy the " +
		"whole token without spaces, line breaks, or anything else."
	apiKey = "This looks like an Anthropic API key, but afakt needs the Claude Code token you get " +
		"by running claude setup-token"
	noToken = "This isn't a whole Claude Code token, so copy the token starting with " +
		oauthPrefix + " from claude setup-token without spaces or line breaks."
)

var (
	versionRe = regexp.MustCompile(`^([0-9]+\.[0-9]+\.[0-9]+) \(Claude Code\)$`)
	tokenRe   = regexp.MustCompile(`^` + oauthPrefix + `[0-9]{2}-[A-Za-z0-9_-]{40,240}$`)
)

// Claude returns the vendortool specification for the claude CLI.
func Claude(personHome string) vendortool.Vendor {
	return vendortool.Vendor{
		Name: "claude", Folders: vendortool.InstallFolders(personHome), Answer: versionRe,
		Oldest: "v2.1.346", Before: "v2.2.0",
	}
}

// Provider completes and checks claude-code-oauth-token secrets.
type Provider struct{ claude vendortool.Vendor }

var (
	_ app.Provider = (*Provider)(nil)
	_ app.Preparer = (*Provider)(nil)
)

// New returns a provider for claude-code-oauth-token secrets.
func New(claude vendortool.Vendor) *Provider { return &Provider{claude: claude} }

// Prepare finds claude as Check does, and returns the path of the program.
func (p *Provider) Prepare(ctx context.Context, home string) (string, error) {
	tool, err := p.claude.Find(ctx, home)

	return tool.Path(), err
}

// Complete refuses anything but a whole Claude Code OAuth token.
func (*Provider) Complete(data secrets.Data) (secrets.Result, error) {
	var result secrets.Result

	raw := []byte(data.Text(secrets.ClaudeCodeOAuthToken.Field()))
	trimmed := bytes.TrimSpace(raw)

	err := validateToken(trimmed)
	if err != nil {
		return result, err
	}

	result.Data = secrets.TextData(secrets.ClaudeCodeOAuthToken.Field(), string(trimmed))
	result.Expires = time.Now().UTC().Add(tokenLifetime)

	return result, nil
}

// validateToken refuses a value with spaces or line breaks inside, and doesn't remove them.
// Without its line break, a token with the word Store on the next line looks like a whole
// token, and the server would save that if the request skips the check.
func validateToken(raw []byte) error {
	switch {
	case tokenRe.Match(raw):
		return nil
	case bytes.Contains(raw, []byte(oauthPrefix)):
		return errCode(secrets.ValueInvalid, damagedToken)
	case bytes.Contains(raw, []byte(apiKeyPrefix)):
		return errCode(secrets.ValueInvalid, apiKey)
	}

	return errCode(secrets.ValueInvalid, noToken)
}

func callFailure(ctx context.Context, code secrets.Code) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return errCode(secrets.Cancelled, "")
	}

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errCode(secrets.Timeout, "")
	}

	return errCode(code, "")
}

func errCode(code secrets.Code, detail string) error {
	return &secrets.Error{Code: code, Detail: detail}
}
