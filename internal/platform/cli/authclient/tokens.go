// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package authclient

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/sdk/go/auth"
)

// ReadTokens returns only the metadata of sign-in tokens.
func ReadTokens(ctx context.Context, server *auth.ClientWithResponses) ([]auth.AuthToken, error) {
	response, err := server.ListAuthTokensWithResponse(ctx)
	if err != nil {
		return nil, Failure(err)
	}

	if response.JSON200 == nil || response.JSON200.Tokens == nil {
		return nil, AnswerError()
	}

	for _, record := range response.JSON200.Tokens {
		_, err := time.Parse(time.RFC3339Nano, record.ExpiresAt)
		if !TokenID(record.Id) || err != nil {
			return nil, AnswerError()
		}

		if record.UsedBy != nil && !SessionID(record.UsedBy.SessionID) {
			return nil, AnswerError()
		}
	}

	return response.JSON200.Tokens, nil
}

// FindToken returns the token to preview, including any sign-in that used it.
func FindToken(
	ctx context.Context,
	server *auth.ClientWithResponses,
	identifier string,
) (auth.AuthToken, error) {
	records, err := ReadTokens(ctx, server)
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
