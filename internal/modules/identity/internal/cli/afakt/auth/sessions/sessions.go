// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package sessions reads the server's sign-in records.
package sessions

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/client"
	"go.tbhb.dev/afakt/sdk/go/auth"
)

// Read returns the server's sign-ins in the order it sent them.
func Read(ctx context.Context, server *auth.ClientWithResponses) ([]auth.AuthSession, error) {
	response, err := server.ListAuthSessionsWithResponse(ctx)
	if err != nil {
		return nil, client.Failure(err)
	}

	if response.JSON200 == nil || response.JSON200.Sessions == nil {
		return nil, client.AnswerError()
	}

	for _, record := range response.JSON200.Sessions {
		_, err := time.Parse(time.RFC3339Nano, record.SignedInAt)
		if !client.SessionID(record.Id) || err != nil {
			return nil, client.AnswerError()
		}

		if record.CertificateExpiresAt != nil {
			_, err := time.Parse(time.RFC3339Nano, *record.CertificateExpiresAt)
			if err != nil {
				return nil, client.AnswerError()
			}
		}
	}

	return response.JSON200.Sessions, nil
}
