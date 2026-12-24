// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/serverapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/config"
)

const (
	previousFile = databaseFile + ".previous"
	tryInterval  = 100 * time.Millisecond
	tryLimit     = time.Minute
)

var (
	errTryStore = errors.New("--try needs a built-in database on disk: " +
		"set AFAKT_STORAGE_ASSETS to an absolute path, and no PostgreSQL database")
	errTryEnded = errors.New("the server stopped before it was ready")
	errTryLimit = fmt.Errorf("the server wasn't ready within %s", tryLimit)
)

// Try starts the server on a copy of its database, and stops it once it's ready. A
// server that uses the database can go on meanwhile. After a success, the copy is
// left beside the database, as it was before this version changed anything.
func Try(ctx context.Context, log *slog.Logger, cfg config.Config) error {
	store := cfg.Folders.Store
	if cfg.PostgresURL != "" || !filepath.IsAbs(store) {
		return errTryStore
	}

	// The folder isn't a temporary one, because the path of a socket has a limit. A
	// killed try leaves it.
	folder := filepath.Join(store, "try")

	err := os.RemoveAll(folder)
	if err == nil {
		err = config.PrepareDirectory(folder)
	}

	if err != nil {
		return fmt.Errorf("prepare the try: %w", err)
	}

	defer func() { _ = os.RemoveAll(folder) }()

	copied, err := copyForTry(ctx, store, folder)
	if err != nil {
		return err
	}

	err = tryServer(ctx, log, tryConfig(cfg, folder))
	if err != nil || !copied {
		return err
	}

	err = os.Rename(filepath.Join(folder, previousFile), filepath.Join(store, previousFile))
	if err != nil {
		return fmt.Errorf("keep the copy of the database: %w", err)
	}

	return nil
}

// copyForTry puts two copies of the database into folder: one for the server, and
// one that stays as it is. It returns false if there's no database.
func copyForTry(ctx context.Context, store, folder string) (bool, error) {
	database, previous := filepath.Join(store, databaseFile), filepath.Join(folder, previousFile)

	_, err := os.Stat(database)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	if err == nil {
		err = sqlite.Copy(ctx, database, previous)
	}

	if err == nil {
		err = sqlite.Copy(ctx, previous, filepath.Join(folder, databaseFile))
	}

	if err != nil {
		return false, fmt.Errorf("copy for the try: %w", err)
	}

	return true, nil
}

// tryConfig keeps everything of the server in folder and on this computer. The
// socket is always set, because the default one can belong to a running server. Its
// name is shorter than the default one's, so that its path fits wherever that does.
func tryConfig(cfg config.Config, folder string) config.Config {
	var none config.Addresses

	cfg.Addresses, cfg.Port = none, 0
	cfg.Folders.Store, cfg.Folders.Runtime = folder, folder
	cfg.Server = config.Server{
		API: "127.0.0.1", Socket: filepath.Join(folder, "s"),
		UnauthenticatedBinds: []string{"loopback", unixNetwork},
	}

	return cfg
}

// tryServer runs the server until it's ready. Without the lock, it neither reads a
// secret value nor deletes one, so it gets no store for them.
func tryServer(ctx context.Context, log *slog.Logger, cfg config.Config) error {
	err := cfg.Server.Validate()
	if err != nil {
		return fmt.Errorf("%w", err)
	}

	serverCtx, stop := context.WithCancel(ctx)
	defer stop()

	ended := make(chan error, 1)

	go func() {
		ended <- runLocked(serverCtx, log, cfg, noLock{memoryLock{}}, nil, nil, nil, nil)
	}()

	client := serverapi.New(func() (string, error) { return cfg.Server.Socket, nil })

	return awaitReady(ctx, stop, ended, func(ctx context.Context) error {
		_, err := client.ServerStatus(ctx)

		return err //nolint:wrapcheck // Only its type counts.
	})
}

// awaitReady asks ready until it succeeds, then stops the server and waits for its
// end. It fails if the server ends earlier, or isn't ready in time.
func awaitReady(
	ctx context.Context, stop func(), ended <-chan error, ready func(context.Context) error,
) error {
	limit := time.NewTimer(tryLimit)
	defer limit.Stop()

	ticker := time.NewTicker(tryInterval)
	defer ticker.Stop()

	for {
		select {
		case err := <-ended:
			// The server also ends without an error when ctx does.
			return fmt.Errorf("try: %w", cmp.Or(err, ctx.Err(), errTryEnded))
		case <-limit.C:
			stop()

			return errors.Join(errTryLimit, <-ended)
		case <-ticker.C:
		}

		// Waiting doesn't help on a system that can't tell who answers on a socket.
		err := ready(ctx)
		if err != nil && !errors.Is(err, errors.ErrUnsupported) {
			continue
		}

		stop()

		end := <-ended
		if err != nil {
			return fmt.Errorf("try: %w", errors.Join(err, end))
		}

		return nil // It was ready, so its end doesn't matter.
	}
}
