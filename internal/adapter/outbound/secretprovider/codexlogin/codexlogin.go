// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package codexlogin imports a Codex sign-in from an auth.json file.
package codexlogin

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// Provider creates and checks codex-login secrets.
type Provider struct{}

// Create asks for the whole file and preserves its bytes.
func (Provider) Create(
	ctx context.Context, _ string, person port.SecretPerson, _ port.SecretOptions,
) (port.SecretResult, error) {
	var result port.SecretResult

	value, err := person.Ask(ctx, port.SecretQuestion{
		Prompt: "Supply the contents of Codex's auth.json.",
		Hidden: true, File: true, Choices: nil,
	})
	if err != nil {
		return result, &port.SecretError{Code: port.SecretInternal, Detail: "", Granted: false}
	}

	result.Value = value

	return result, nil
}

// Check reads the access token's expiry locally. It sends nothing to ChatGPT.
func (Provider) Check(_ context.Context, _ string, value port.SecretValue) (port.SecretAccount, error) {
	var account port.SecretAccount

	raw := value.Reveal()
	defer clear(raw)

	_, _, expiry, err := secret.ParseCodexLogin(raw)
	if err != nil {
		return account, &port.SecretError{Code: port.SecretValueInvalid, Detail: err.Error(), Granted: false}
	}

	if !time.Now().Before(expiry) {
		return account, &port.SecretError{
			Code: port.SecretValueInvalid, Detail: "tokens.access_token.exp has passed. Sign in to Codex again.",
			Granted: false,
		}
	}

	account.Expires = expiry

	return account, nil
}
