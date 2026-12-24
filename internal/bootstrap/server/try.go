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

	database, previous := filepath.Join(store, databaseFile), filepath.Join(folder, previousFile)

	_, err = os.Stat(database)
	if errors.Is(err, fs.ErrNotExist) {
		return tryServer(ctx, log, cfg, folder)
	}

	// The server changes the second copy, and the first one stays as it is.
	if err == nil {
		err = sqlite.Copy(ctx, database, previous)
	}

	if err == nil {
		err = sqlite.Copy(ctx, previous, filepath.Join(folder, databaseFile))
	}

	if err == nil {
		err = tryServer(ctx, log, cfg, folder)
	}

	if err == nil {
		err = os.Rename(previous, filepath.Join(store, previousFile))
	}

	if err != nil {
		return fmt.Errorf("try: %w", err)
	}

	return nil
}

// tryServer runs the server with everything of its own in folder, until it's ready.
// Without the lock, it neither reads a secret value nor deletes one, so it gets no
// store for them.
func tryServer(ctx context.Context, log *slog.Logger, cfg config.Config, folder string) error {
	var none config.Addresses

	cfg.Addresses, cfg.Port = none, 0
	cfg.Folders.Store, cfg.Folders.Runtime = folder, folder
	// The default socket can belong to a running server. The name is shorter than that
	// one's, so that the path fits wherever the default one does.
	cfg.Server = config.Server{
		API: "127.0.0.1", Socket: filepath.Join(folder, "s"),
		UnauthenticatedBinds: []string{"loopback", unixNetwork},
	}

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
			return fmt.Errorf("start the server: %w", cmp.Or(err, ctx.Err(), errTryEnded))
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
			return fmt.Errorf("ask the server: %w", errors.Join(err, end))
		}

		return nil // It was ready, so its end doesn't matter.
	}
}
