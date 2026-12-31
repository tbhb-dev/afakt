// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package githubtoken takes a personal access token of GitHub. It looks only at the form
// of a token, and never asks GitHub about one.
package githubtoken

import (
	"context"
	"crypto/rand"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
)

// The prefixes that GitHub documents for personal access tokens.
const (
	classicPrefix     = "ghp_"
	fineGrainedPrefix = "github_pat_"
)

// Provider creates github-token secrets.
type Provider struct{}

var (
	_ app.Provider      = (*Provider)(nil)
	_ app.Placeholderer = (*Provider)(nil)
)

// New returns a provider for github-token secrets.
func New() *Provider { return new(Provider) }

// Placeholder returns a new made-up text in the form of a classic token, which
// GitHub's programs expect. It has no marker that tells it from one.
func (*Provider) Placeholder() string {
	const length = 36

	// One rand.Text has 26 letters and digits, so two cover the body.
	return classicPrefix + (rand.Text() + rand.Text())[:length]
}

// Complete takes the space around the value, and keeps what's left if it has the form of a
// personal access token: one line that starts with one of GitHub's two prefixes.
func (*Provider) Complete(data secrets.Data) (secrets.Result, error) {
	var result secrets.Result

	token := strings.TrimSpace(data.Text(secrets.GitHubToken.Field()))

	// The refusals are constants, so that none has a part of the value.
	switch {
	case token == "":
		return result, refused("give a token")
	case strings.ContainsAny(token, "\r\n"):
		return result, refused("a token is one line")
	case !prefixed(token, classicPrefix) && !prefixed(token, fineGrainedPrefix):
		return result, refused("give a personal access token of GitHub, which starts with " +
			classicPrefix + " or " + fineGrainedPrefix)
	}

	result.Data = secrets.TextData(secrets.GitHubToken.Field(), token)

	return result, nil
}

// Check is Complete's check again, because it asks GitHub nothing.
func (p *Provider) Check(
	_ context.Context, _ string, data secrets.Data,
) (secrets.Account, error) {
	_, err := p.Complete(data)

	return secrets.Account{Name: "", Expires: time.Time{}}, err
}

// prefixed says whether something follows the prefix.
func prefixed(token, prefix string) bool {
	rest, found := strings.CutPrefix(token, prefix)

	return found && rest != ""
}

func refused(rule string) error {
	return &secrets.Error{Code: secrets.ValueInvalid, Detail: "token: " + rule}
}
