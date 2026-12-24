// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/config"
)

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

func openStore(ctx context.Context, state string) (sqlite.Store, error) {
	return openPrepared(ctx, state, config.PrepareDirectory)
}

func openPrepared(
	ctx context.Context, state string, prepare func(string) error,
) (sqlite.Store, error) {
	path := ":memory:"

	if state != "" {
		if !filepath.IsAbs(state) {
			return sqlite.Store{}, fmt.Errorf("AFAKT_STORAGE_ASSETS: %w", os.ErrInvalid)
		}

		err := prepare(state)
		if err != nil {
			return sqlite.Store{}, fmt.Errorf("create workload state: %w", err)
		}

		path = filepath.Join(state, "server.db")
	}

	store, err := sqlite.Open(ctx, path)
	if err != nil {
		return store, fmt.Errorf("open store %s: %w", path, err)
	}

	return store, nil
}
