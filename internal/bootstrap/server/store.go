// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/adapter/outbound/serverfiles"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/port"
)

const databaseFile = "server.db"

// prepareFolder makes one of the server's folders private, and warns when that
// changed its permissions. The warning names the folder by its use, because
// logs don't contain paths.
func prepareFolder(ctx context.Context, log *slog.Logger, use, path string) error {
	before, _ := os.Lstat(path)

	err := config.PrepareDirectory(path)
	if err != nil {
		return err //nolint:wrapcheck // Has the path.
	}

	after, _ := os.Lstat(path)
	if before != nil && after != nil && before.Mode() != after.Mode() {
		log.WarnContext(ctx, "changed a folder's permissions", "folder", use,
			"before", before.Mode().String(), "after", after.Mode().String())
	}

	return nil
}

// connectStore opens the database in PostgreSQL, or else the server's own.
func connectStore(ctx context.Context, cfg config.Config) (postgres.Store, error) {
	if cfg.PostgresURL != "" {
		//nolint:wrapcheck // Callers wrap with server context.
		return postgres.Connect(ctx, cfg.PostgresURL, cfg.PostgresPasswordFile)
	}

	return openStore(ctx, cfg.Folders.Store)
}

// onDisk says whether the server has its own database in a file.
func onDisk(cfg config.Config) bool { return cfg.PostgresURL == "" && cfg.Folders.Store != "" }

// databaseFiles returns the files of the server's own database that have to stay in place.
// The caller has opened the database. A server without a lock has no lock file.
func databaseFiles(
	log *slog.Logger, cfg config.Config, lock port.ServerLock,
) (*serverfiles.Files, error) {
	files := serverfiles.New(log)
	if !onDisk(cfg) {
		return files, nil
	}

	err := files.Add(serverfiles.Database, filepath.Join(cfg.Folders.Store, databaseFile))
	if held, ok := lock.(*sqlite.ServerLock); ok && err == nil {
		err = files.Add(serverfiles.Database, held.Path())
	}

	if err != nil {
		return nil, fmt.Errorf("watch the database's files: %w", err)
	}

	return files, nil
}

func openStore(ctx context.Context, state string) (sqlite.Store, error) {
	path := ":memory:"

	if state != "" {
		if !filepath.IsAbs(state) {
			return sqlite.Store{}, fmt.Errorf("AFAKT_STORAGE_ASSETS: %w", os.ErrInvalid)
		}

		err := config.PrepareDirectory(state)
		if err != nil {
			return sqlite.Store{}, fmt.Errorf("create workload state: %w", err)
		}

		path = filepath.Join(state, databaseFile)
	}

	store, err := sqlite.Open(ctx, path)
	if err != nil {
		return store, fmt.Errorf("open store %s: %w", path, err)
	}

	return store, nil
}
