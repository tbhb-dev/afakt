// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

// Database is what Start needs of a server's database.
type Database interface {
	Records
	AuditLog
	// DeploymentID returns the name that keeps this database's values apart from another
	// server's in the same store of values.
	DeploymentID(ctx context.Context) (string, error)
}

// Start returns the secrets service of a server, and runs Recover before the server serves
// requests if sole says that no other server uses the database. Store failures are warned
// and do not stop the server; a lost lock or broken audit log is fatal. Without sole, an
// orphaned value looks like one that another server is creating, so such a server leaves
// it. Secrets are unavailable if the database can't say its deployment ID, because no
// other name keeps its values apart from another server's.
func Start(
	ctx context.Context, log *slog.Logger, database Database, auth Authority, sole bool,
	values ValueStore,
) (*Service, error) {
	deployment, err := database.DeploymentID(ctx)
	// ast-grep-ignore: fault-handling-002 -- The server can show records but won't grant secret values.
	if err != nil {
		log.ErrorContext(ctx, "secrets unavailable: the database didn't give its ID", "error", err)

		return New(database, values, database, ownership.Unavailable{}, log, ""), nil
	}

	service := New(database, values, database, auth, log, deployment)
	if !sole {
		return service, nil
	}

	err = service.Recover(ctx)
	if errors.Is(err, ownership.ErrServerLockLost) || errors.Is(err, secrets.ErrAuditUnavailable) {
		return nil, fmt.Errorf("recover secrets: %w", err)
	}

	// ast-grep-ignore: fault-handling-002 -- The server starts anyway, and the next start tries again.
	if err != nil {
		log.WarnContext(ctx, "secret recovery incomplete", "error", err)
	}

	return service, nil
}
