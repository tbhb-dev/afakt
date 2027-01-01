// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package authclient

import (
	"context"
	"time"
	"uuid"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	"go.tbhb.dev/afakt/sdk/go/auth"
)

// ReadSessions returns the server's sign-ins in the order it sent them.
func ReadSessions(
	ctx context.Context,
	server *auth.ClientWithResponses,
) ([]auth.AuthSession, error) {
	response, err := server.ListAuthSessionsWithResponse(ctx)
	if err != nil {
		return nil, safeReadError(err)
	}

	if response.JSON200 == nil || response.JSON200.Sessions == nil {
		return nil, serverfailure.AnswerError()
	}

	for _, record := range response.JSON200.Sessions {
		id, idErr := uuid.Parse(record.Id)
		_, dateErr := time.Parse(time.RFC3339Nano, record.SignedInAt)

		if idErr != nil || id.String() != record.Id || dateErr != nil {
			return nil, serverfailure.AnswerError()
		}

		if record.CertificateExpiresAt != nil {
			_, err := time.Parse(time.RFC3339Nano, *record.CertificateExpiresAt)
			if err != nil {
				return nil, serverfailure.AnswerError()
			}
		}
	}

	return response.JSON200.Sessions, nil
}

func safeReadError(err error) error {
	failure := serverfailure.ServerError(err)
	if _, coded := cli.ErrorCode(failure); coded || cli.Interrupted(failure) {
		return failure
	}

	// A transport error can quote a malformed HTTP response.
	return serverfailure.AnswerError()
}
