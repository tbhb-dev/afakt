// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vendortool

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/driver/folders/host"
)

const signInFolder = "sign-ins" // Beside the database.

// PrepareSignIns returns the folders for vendors' tools beside a server's database in
// store, after it has deleted what a crash left there. The homes are in the path that
// trustedPath returned, not the one that the caller gave, so a link that someone moves
// later leads nowhere new. If this server can't create secrets, it returns the reason
// instead: its database is in PostgreSQL or in memory, another user could reach the
// folders, or the folder failed for another reason that the log names. The caller holds
// the lock of store, so whatever is left there belongs to a dead server.
func PrepareSignIns(
	ctx context.Context, log *slog.Logger, store string, postgres bool,
) (Homes, error) {
	var none Homes

	if store == "" {
		if postgres {
			return none, secrets.ErrPostgres
		}

		return none, secrets.ErrMemoryDatabase
	}

	trusted, err := trustedPath(store)
	homes := Homes{Root: filepath.Join(trusted, signInFolder)}

	if err == nil {
		err = host.New().PrepareDirectory(homes.Root)
	}

	// ast-grep-ignore: fault-handling-002 -- The server starts, and refuses to create secrets.
	if err != nil {
		log.WarnContext(ctx, "the server can't create secrets", "error", err)
		warnLeft(ctx, log, store)

		if postgres {
			return none, secrets.ErrPostgres
		}

		if errors.Is(err, secrets.ErrOpenFolder) {
			return none, secrets.ErrOpenFolder
		}

		return none, secret.ErrSecretStoreUnavailable
	}

	err = homes.Sweep(ctx)
	if err != nil {
		log.WarnContext(ctx, "cleanup of old sign-ins incomplete", "error", err)
	}

	if postgres {
		return none, secrets.ErrPostgres
	}

	return homes, nil
}

// warnLeft names the folder for vendors' tools if a crash left something there that this
// server doesn't delete, because another user could reach the folder.
func warnLeft(ctx context.Context, log *slog.Logger, store string) {
	folder := filepath.Join(store, signInFolder)

	left, _ := os.ReadDir(folder) // Usually, there's no such folder.
	if len(left) > 0 {
		log.WarnContext(ctx, "an old sign-in is left and can hold a token", "folder", folder)
	}
}
