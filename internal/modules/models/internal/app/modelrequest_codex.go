// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// accountField names the ChatGPT account of a Codex request.
const accountField = "ChatGPT-Account-ID"

// Credential is what takes the place of a harness's placeholder.
type Credential struct {
	Token string
	// AccountID is the ChatGPT account of a Codex sign-in, and empty for other providers.
	AccountID string
	// ExpiresAt is when the access token ends, or zero if afakt doesn't know.
	ExpiresAt time.Time
}

// credentialOf reads the credential from the secret value of the profile. For Codex,
// the value is the file auth.json, for agy it's antigravity-oauth-token-unified, and for every
// other provider, it's the token.
func credentialOf(profile models.Ref, value string) (Credential, error) {
	if profile.Provider == models.Agy {
		return agyCredential(profile, value)
	}

	if profile.Provider != models.Codex {
		return Credential{Token: value, AccountID: "", ExpiresAt: time.Time{}}, nil
	}

	token, account, end, err := secrets.ParseCodexLogin([]byte(value))
	if err != nil {
		return Credential{}, unresolved(profile, secrets.ErrUnusable)
	}

	return Credential{Token: token, AccountID: account, ExpiresAt: end}, nil
}

// credential returns what reads the request's credential from its secret value.
func (w *callerWriter) credential(
	secretValue func() (string, error),
) func() (Credential, error) {
	return func() (Credential, error) {
		value, err := secretValue()
		if err != nil {
			return Credential{}, err
		}

		cred, err := credentialOf(w.binding.Profile, value)
		if err != nil {
			return Credential{}, err
		}

		reply := checkExpiry(w.binding.Profile, cred.ExpiresAt)
		if reply != nil {
			return Credential{}, reply
		}

		w.expiresAt = cred.ExpiresAt

		return cred, nil
	}
}

// setAccount gives every account line the value account, so that none of the guest's
// goes with the token. Without such a line, it adds one.
func setAccount(header []models.HeaderField, account string) []models.HeaderField {
	isAccount := func(field models.HeaderField) bool {
		return strings.EqualFold(field.Name, accountField)
	}

	if !slices.ContainsFunc(header, isAccount) {
		return append(header, models.HeaderField{Name: accountField, Value: account})
	}

	for index, field := range header {
		if isAccount(field) {
			header[index].Value = account
		}
	}

	return header
}
