// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package tokens reads sign-in token records for listing and deletion.
package tokens

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/client"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/sdk/go/auth"
)

// Read returns only the metadata of sign-in tokens.
func Read(ctx context.Context, server *auth.ClientWithResponses) ([]auth.AuthToken, error) {
	response, err := server.ListAuthTokensWithResponse(ctx)
	if err != nil {
		return nil, client.Failure(err)
	}

	if response.JSON200 == nil || response.JSON200.Tokens == nil {
		return nil, client.AnswerError()
	}

	for _, record := range response.JSON200.Tokens {
		_, err := time.Parse(time.RFC3339Nano, record.ExpiresAt)
		if !client.TokenID(record.Id) || err != nil {
			return nil, client.AnswerError()
		}

		if record.UsedBy != nil && !client.SessionID(record.UsedBy.SessionID) {
			return nil, client.AnswerError()
		}
	}

	return response.JSON200.Tokens, nil
}

// Find returns the token to preview, including any sign-in that used it.
func Find(
	ctx context.Context,
	server *auth.ClientWithResponses,
	identifier string,
) (auth.AuthToken, error) {
	records, err := Read(ctx, server)
	if err != nil {
		return auth.AuthToken{}, err
	}

	for _, record := range records {
		if record.Id == identifier {
			return record, nil
		}
	}

	return auth.AuthToken{}, cli.NewCodeError("not-found", "No sign-in token has this ID.")
}
