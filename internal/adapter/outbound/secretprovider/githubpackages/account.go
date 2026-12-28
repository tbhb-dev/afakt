// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package githubpackages checks classic GitHub tokens for package access.
package githubpackages

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	accountName  = "tbhb-agent"
	scopeHeader  = "X-Oauth-Scopes"
	expiryHeader = "Github-Authentication-Token-Expiration"
	utcDate      = "2006-01-02 15:04:05 UTC"
	offsetDate   = "2006-01-02 15:04:05 -0700"
)

func readAccount(
	ctx context.Context, res *http.Response, now time.Time,
) (port.SecretAccount, error) {
	var none port.SecretAccount

	scopes := res.Header.Values(scopeHeader)
	if len(scopes) != 1 || scopes[0] != "read:packages" {
		return none, errCode(secret.ValueRefused,
			"the token needs the scope read:packages and no other")
	}

	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	defer clear(data)

	if err != nil || len(data) > maxResponseBytes {
		return none, callFailure(ctx, secret.CheckFailed)
	}

	var user struct {
		Login string `json:"login"`
	}
	if json.Unmarshal(data, &user) != nil {
		return none, errCode(secret.CheckFailed, "GitHub returned an unreadable account")
	}

	if user.Login != accountName {
		return none, errCode(secret.ValueRefused,
			"the token has to belong to the account tbhb-agent")
	}

	expires, err := readExpiration(res.Header.Values(expiryHeader), now)
	if err != nil {
		return none, err
	}

	return port.SecretAccount{Name: user.Login, Expires: expires}, nil
}

func readExpiration(dates []string, now time.Time) (time.Time, error) {
	if len(dates) == 0 || dates[0] == "" {
		return time.Time{}, errCode(secret.ValueRefused, "the token needs an end date")
	}

	date, layout := dates[0], utcDate
	if len(date) == len(offsetDate) {
		layout = offsetDate
	}

	expires, err := time.Parse(layout, date)

	switch {
	case len(dates) != 1 || err != nil || len(date) != len(layout) || expires.IsZero():
		return time.Time{}, errCode(secret.CheckFailed, "GitHub's end date can't be read")
	case expires.After(now.Add(366 * 24 * time.Hour)):
		return time.Time{}, errCode(secret.ValueRefused, "the token has to end within 366 days")
	default:
		return expires.UTC(), nil
	}
}
