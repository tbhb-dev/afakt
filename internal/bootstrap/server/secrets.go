// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/agylogin"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/claudecode"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/codexlogin"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/githubpackages"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/postgres"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vendortool"
	app "go.tbhb.dev/afakt/internal/app/ownership"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	defaultProject    = "project_01kc000000e008000000000001" // The database's migrations add it.
	lockCheckInterval = 15 * time.Second
	signInFolder      = "sign-ins" // Beside the database.
)

// takeLocks takes the locks that the settings ask for. A server with PostgreSQL also
// locks its folder, on the lock file of a server.db that it doesn't have.
func takeLocks(ctx context.Context, log *slog.Logger, cfg config.Config) (app.Hold, error) {
	var folder, database app.Locker = app.Memory{}, nil

	if cfg.Folders.Store != "" {
		folder = sqlite.ServerLocker{
			Path: filepath.Join(cfg.Folders.Store, databaseFile),
			Prepare: func(ctx context.Context) error {
				return config.PrepareFolder(ctx, log, "database", cfg.Folders.Store)
			},
		}
	}

	if cfg.PostgresURL != "" {
		database = postgres.ServerLocker{
			Address:      cmp.Or(cfg.PostgresDirectURL, cfg.PostgresURL),
			PasswordFile: cfg.PostgresPasswordFile,
		}
	}

	//nolint:wrapcheck // Its caller adds that the server failed.
	return app.Take(ctx, log, folder, database, cfg.PostgresDirectURL != "")
}

// startSecrets wires the database records and audit log into the secrets service
// and runs Recover before the server serves requests. Store failures are warned
// and do not stop the server; a lost lock or broken audit log is fatal. Without
// the lock, an orphaned value looks like one that another server is creating,
// so such a server leaves it. Secrets are unavailable if the database can't say its
// deployment ID, because no other name keeps its values apart from another server's.
func startSecrets(
	ctx context.Context, log *slog.Logger, sql postgres.Store,
	hold app.Hold, values port.SecretValueStore,
) (*secrets.Service, error) {
	deployment, err := sql.DeploymentID(ctx)
	// ast-grep-ignore: fault-handling-002 -- The server can show records but won't grant secret values.
	if err != nil {
		log.ErrorContext(ctx, "secrets unavailable: the database didn't give its ID", "error", err)

		return secrets.New(sql, values, sql, app.None{}, log, ""), nil
	}

	service := secrets.New(sql, values, sql, hold.Authority, log, deployment)
	if !hold.Sole {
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

// secretProviders returns the providers of the types that this server can create.
func secretProviders() map[secret.Type]port.SecretProvider {
	home, _ := os.UserHomeDir() // Without one, a vendor's tool can only be in the system's folders.

	//nolint:exhaustive // The other types have no provider here yet.
	return map[secret.Type]port.SecretProvider{
		secret.AgyLogin:             agylogin.New(agylogin.Agy(home)),
		secret.ClaudeCodeOAuthToken: claudecode.New(claudecode.Claude(home)),
		secret.CodexLogin:           codexlogin.New(codexlogin.Codex(home)),
		secret.GitHubPackagesToken:  githubpackages.New(nil, nil),
	}
}

func newCreator(
	ctx context.Context, log *slog.Logger, cfg config.Config,
	service *secrets.Service, providers map[secret.Type]port.SecretProvider,
) *secrets.Creator {
	homes, refusal := signInHomes(ctx, log, cfg)

	return secrets.NewCreator(service, providers, homes, refusal)
}

// signInHomes returns the folders for vendors' tools, after it has deleted what a crash
// left there. If this server can't create secrets, it returns the reason instead: its
// database is in PostgreSQL or in memory, another user could reach the folders, or the
// folder failed for another reason that the log names. The caller holds the lock of the
// folder, so whatever is left there belongs to a dead server.
func signInHomes(
	ctx context.Context, log *slog.Logger, cfg config.Config,
) (vendortool.Homes, error) {
	var none vendortool.Homes

	if cfg.Folders.Store == "" {
		if cfg.PostgresURL != "" {
			return none, secrets.ErrPostgres
		}

		return none, secrets.ErrMemoryDatabase
	}

	store, err := trustedPath(cfg.Folders.Store)
	homes := vendortool.Homes{Root: filepath.Join(store, signInFolder)}

	if err == nil {
		err = config.PrepareDirectory(homes.Root)
	}

	// ast-grep-ignore: fault-handling-002 -- The server starts, and refuses to create secrets.
	if err != nil {
		log.WarnContext(ctx, "the server can't create secrets", "error", err)
		warnLeft(ctx, log, cfg.Folders.Store)

		if cfg.PostgresURL != "" {
			return none, secrets.ErrPostgres
		}

		if errors.Is(err, secrets.ErrOpenFolder) {
			return none, secrets.ErrOpenFolder
		}

		return none, port.ErrSecretStoreUnavailable
	}

	err = homes.Sweep()
	if err != nil {
		log.WarnContext(ctx, "cleanup of old sign-ins incomplete", "error", err)
	}

	if cfg.PostgresURL != "" {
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

// watchLock polls lock.Held at interval, also when idle, and cancels the server
// context as soon as the lock is lost.
func watchLock(
	ctx context.Context, cancel context.CancelFunc, lock secrets.Authority,
	interval time.Duration, log *slog.Logger,
) (func(), func() error) {
	watchCtx, stopWatch := context.WithCancel(ctx)
	done := make(chan struct{})

	var lost atomic.Pointer[error]

	go func() {
		defer close(done)

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-watchCtx.Done():
				return
			case <-ticker.C:
				err := lock.Held(watchCtx)
				if err != nil {
					lost.Store(&err)
					log.ErrorContext(watchCtx, "server lock lost", "error", err)
					cancel()

					return
				}
			}
		}
	}()

	return func() { stopWatch(); <-done }, func() error {
		if ptr := lost.Load(); ptr != nil {
			return *ptr
		}

		return nil
	}
}
