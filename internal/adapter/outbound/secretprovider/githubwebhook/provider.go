// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package githubwebhook takes the secret that GitHub signs webhooks with.
package githubwebhook

import (
	"context"
	"strings"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// Provider takes a webhook's secret as it is. No vendor can check one.
type Provider struct{}

var _ secrets.Provider = Provider{}

// Complete refuses space or a line break at either end, and trims nothing. A trimmed value
// could be shorter than the schema allows, and an untrimmed one matches no signature.
func (Provider) Complete(data secret.Data) (secret.Result, error) {
	var result secret.Result

	field := secret.GitHubWebhookSecret.Field()
	if value := data.Text(field); value != strings.TrimSpace(value) {
		return result, &secret.Error{
			Code: secret.ValueInvalid, Detail: field + ": space or a line break at an end",
		}
	}

	result.Data = data

	return result, nil
}

// Check passes every value.
func (Provider) Check(context.Context, string, secret.Data) (secret.Account, error) {
	var account secret.Account

	return account, nil
}
