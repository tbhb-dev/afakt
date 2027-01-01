// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package authclient

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/sdk/go/auth"
)

// ReadSessions returns the server's sign-ins in the order it sent them.
func ReadSessions(
	ctx context.Context,
	server *auth.ClientWithResponses,
) ([]auth.AuthSession, error) {
	response, err := server.ListAuthSessionsWithResponse(ctx)
	if err != nil {
		return nil, Failure(err)
	}

	if response.JSON200 == nil || response.JSON200.Sessions == nil {
		return nil, AnswerError()
	}

	for _, record := range response.JSON200.Sessions {
		_, err := time.Parse(time.RFC3339Nano, record.SignedInAt)
		if !SessionID(record.Id) || err != nil {
			return nil, AnswerError()
		}

		if record.CertificateExpiresAt != nil {
			_, err := time.Parse(time.RFC3339Nano, *record.CertificateExpiresAt)
			if err != nil {
				return nil, AnswerError()
			}
		}
	}

	return response.JSON200.Sessions, nil
}
