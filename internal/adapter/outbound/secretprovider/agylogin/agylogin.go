// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package agylogin saves agy's sign-in, which is its file antigravity-oauth-token.
package agylogin

import (
	"bytes"
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// Provider creates agy-login secrets. It can't check them yet.
type Provider struct{}

var _ port.SecretProvider = (*Provider)(nil)

// New returns the provider.
func New() *Provider { return &Provider{} }

// Create asks for the whole file and keeps its bytes, without space at either end.
func (*Provider) Create(
	ctx context.Context, _ string, person port.SecretPerson, _ port.SecretOptions,
) (port.SecretResult, error) {
	var result port.SecretResult

	typed, err := person.Ask(ctx, port.SecretQuestion{
		Prompt: "Supply the contents of agy's file antigravity-oauth-token.",
		Hidden: true, File: true, Choices: nil,
	})
	if err != nil {
		return result, &port.SecretError{Code: port.SecretInternal, Detail: "", Granted: false}
	}

	raw := typed.Reveal()
	defer clear(raw)

	value := bytes.TrimSpace(raw)

	_, err = secret.ParseAgySignIn(value)
	if err != nil {
		return result, &port.SecretError{
			Code: port.SecretValueInvalid, Granted: false,
			Detail: "this isn't a whole agy sign-in: give all of the file " +
				"antigravity-oauth-token, unchanged",
		}
	}

	result.Value = port.NewSecretValue(value)

	return result, nil
}

// Check always fails, so only a request that skips the check can save a sign-in.
func (*Provider) Check(
	context.Context, string, port.SecretValue,
) (port.SecretAccount, error) {
	return port.SecretAccount{Name: "", Expires: time.Time{}}, &port.SecretError{
		Code:    port.SecretCheckFailed,
		Detail:  "afakt can't check an agy sign-in yet",
		Granted: false,
	}
}
