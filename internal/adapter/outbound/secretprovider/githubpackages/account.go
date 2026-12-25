// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package githubpackages

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	accountName = "tbhb-agent"
	utcDate     = "2006-01-02 15:04:05 UTC"
	offsetDate  = "2006-01-02 15:04:05 -0700"
)

func readAccount(ctx context.Context, res *http.Response, now time.Time) (port.SecretAccount, error) {
	var none port.SecretAccount

	scopes := res.Header.Values("X-OAuth-Scopes")
	if len(scopes) != 1 || scopes[0] != "read:packages" {
		return none, errCode(port.SecretValueRefused, "the token needs the scope read:packages and no other")
	}

	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	defer clear(data)

	if err != nil || len(data) > maxResponseBytes {
		return none, callFailure(ctx, port.SecretCheckFailed)
	}

	var user struct {
		Login string `json:"login"`
	}
	if json.Unmarshal(data, &user) != nil {
		return none, errCode(port.SecretCheckFailed, "GitHub returned an unreadable account")
	}

	if user.Login != accountName {
		return none, errCode(port.SecretValueRefused, "the token has to belong to the account tbhb-agent")
	}

	dates := res.Header.Values("GitHub-Authentication-Token-Expiration")
	if len(dates) == 0 || len(dates) == 1 && dates[0] == "" {
		return none, errCode(port.SecretValueRefused, "the token needs an end date")
	}

	expires := parseExpiration(dates[0])
	switch {
	case len(dates) != 1 || expires.IsZero():
		return none, errCode(port.SecretCheckFailed, "GitHub's end date can't be read")
	case expires.After(now.Add(366 * 24 * time.Hour)):
		return none, errCode(port.SecretValueRefused, "the token has to end within 366 days")
	default:
		return port.SecretAccount{Name: user.Login, Expires: expires}, nil
	}
}

func parseExpiration(value string) time.Time {
	layout := utcDate
	if len(value) == len(offsetDate) {
		layout = offsetDate
	}
	if len(value) != len(layout) {
		return time.Time{}
	}

	expires, _ := time.Parse(layout, value)

	return expires.UTC()
}
