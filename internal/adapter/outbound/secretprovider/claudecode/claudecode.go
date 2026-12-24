// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package claudecode asks for a Claude Code OAuth token, and checks one.
package claudecode

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vendortool"
	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	// tokenPrefix is the documented start of Anthropic tokens and API keys.
	tokenPrefix   = "sk-ant-"
	tokenLifetime = 365 * 24 * time.Hour
	requirement   = `anchor apple generic and certificate leaf[subject.OU] = "Q6L2SF6YDW" ` +
		`and identifier "com.anthropic.claude-code"`
)

var (
	versionRe = regexp.MustCompile(`^([0-9]+\.[0-9]+\.[0-9]+) \(Claude Code\)$`)
	tokenRe   = regexp.MustCompile(`^` + tokenPrefix + `oat[0-9]{2}-[A-Za-z0-9_-]{40,240}$`)
)

// Claude returns the vendortool specification for the claude CLI.
func Claude(personHome string) vendortool.Vendor {
	folders := []string{"/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"}
	if filepath.IsAbs(personHome) {
		folders = append([]string{filepath.Join(personHome, ".local", "bin")}, folders...)
	}

	return vendortool.Vendor{
		Name: "claude", Folders: folders, Answer: versionRe,
		Oldest: "v2.1.346", Before: "v2.2.0", Requirement: requirement,
	}
}

// Provider creates and checks claude-code-oauth-token secrets.
type Provider struct{ claude vendortool.Vendor }

var (
	_ port.SecretProvider = (*Provider)(nil)
	_ port.SecretPreparer = (*Provider)(nil)
)

// New returns a provider for claude-code-oauth-token secrets.
func New(claude vendortool.Vendor) *Provider { return &Provider{claude: claude} }

// Prepare finds claude as Check does, and returns the path of the program.
func (p *Provider) Prepare(ctx context.Context, home string) (string, error) {
	tool, err := p.claude.Find(ctx, home)

	return tool.Path(), err
}

// Create prompts the person once for a Claude Code OAuth token.
func (*Provider) Create(
	ctx context.Context, _ string, person port.SecretPerson, _ port.SecretOptions,
) (port.SecretResult, error) {
	var result port.SecretResult

	err := person.Show(ctx, "Run this on a computer with a browser: claude setup-token")
	if err != nil {
		return result, callFailure(ctx, port.SecretInternal)
	}

	question := port.SecretQuestion{
		Prompt: "Paste the token (it stays hidden), then press Ctrl+D:",
		Hidden: true, File: false, Choices: nil,
	}

	answer, err := person.Ask(ctx, question)
	if err != nil {
		return result, callFailure(ctx, port.SecretInternal)
	}

	raw := answer.Reveal()
	defer clear(raw)

	trimmed := bytes.TrimSpace(raw)

	err = validateToken(trimmed)
	if err != nil {
		return result, err
	}

	result.Value = port.NewSecretValue(trimmed)
	result.Expires = time.Now().UTC().Add(tokenLifetime)

	return result, nil
}

func validateToken(raw []byte) error {
	if bytes.HasPrefix(raw, []byte(tokenPrefix+"api")) {
		return errCode(port.SecretValueInvalid, "that is an API key; use anthropic-api-key")
	}

	if !tokenRe.Match(raw) {
		return errCode(port.SecretValueInvalid, "value is not a Claude OAuth token")
	}

	return nil
}

func callFailure(ctx context.Context, code port.SecretCode) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return errCode(port.SecretCancelled, "")
	}

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errCode(port.SecretTimeout, "")
	}

	return errCode(code, "")
}

func errCode(code port.SecretCode, detail string) error {
	return &port.SecretError{Code: code, Detail: detail, Granted: false}
}
