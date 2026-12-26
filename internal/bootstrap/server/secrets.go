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
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
)

const (
	defaultProject    = "project_01kc000000e008000000000001" // The database's migrations add it.
	lockCheckInterval = 15 * time.Second
	signInFolder      = "sign-ins" // Beside the database.
)

var errSharedFolder = errors.New(
	"a second server needs its own AFAKT_STORAGE_ASSETS, port, and server.socket",
)

// memoryLock is the lock of a server without a folder, which no other process shares.
type memoryLock struct{}

func (memoryLock) Held(context.Context) error { return nil }
func (memoryLock) Release() error             { return nil }

// noLock stands for the lock of a server that reaches PostgreSQL only through a
// pooler, or that can't name its secrets. Whatever needs the lock is unavailable.
type noLock struct{ memoryLock }

func (noLock) Held(context.Context) error { return port.ErrSecretStoreUnavailable }

// lockFolder takes the lock that keeps every other server off the folder with
// server.db, link.sock, and sign-ins. A server with PostgreSQL takes it too, on the lock
// file of a server.db that it doesn't have.
//
//nolint:ireturn // The lock of a file, or of nothing.
func lockFolder(ctx context.Context, log *slog.Logger, cfg config.Config) (port.ServerLock, error) {
	if cfg.Folders.Store == "" {
		return memoryLock{}, nil
	}

	if !filepath.IsAbs(cfg.Folders.Store) {
		return nil, fmt.Errorf("AFAKT_STORAGE_ASSETS: %w", os.ErrInvalid)
	}

	err := prepareFolder(ctx, log, "database", cfg.Folders.Store)
	if err != nil {
		return nil, fmt.Errorf("create workload state: %w", err)
	}

	lock, err := sqlite.LockServer(filepath.Join(cfg.Folders.Store, databaseFile))
	if errors.Is(err, port.ErrServerRunning) {
		return nil, fmt.Errorf("%w: %w", err, errSharedFolder)
	}

	if err != nil {
		return nil, err //nolint:wrapcheck // Callers wrap with server context.
	}

	return lock, nil
}

// takeLocks takes the lock of the folder, and then the one of the database in PostgreSQL,
// so that a refused server reaches no database. The built-in database is in the folder and
// has the same lock. It returns the lock of the database, and what releases both.
//
//nolint:ireturn // As lockFolder, or no lock.
func takeLocks(
	ctx context.Context, log *slog.Logger, cfg config.Config,
) (port.ServerLock, func(), error) {
	folder, err := lockFolder(ctx, log, cfg)
	if err != nil {
		return nil, func() {}, err
	}

	if cfg.PostgresURL == "" {
		return folder, func() { _ = folder.Release() }, nil
	}

	database, err := lockVia(ctx, log, cfg)
	if err != nil {
		_ = folder.Release()

		return nil, func() {}, err
	}

	return database, func() { _, _ = database.Release(), folder.Release() }, nil
}

// lockVia takes the lock over the direct address, or else over the only one.
//
//nolint:ireturn // As takeLocks.
func lockVia(ctx context.Context, log *slog.Logger, cfg config.Config) (port.ServerLock, error) {
	address := cmp.Or(cfg.PostgresDirectURL, cfg.PostgresURL)
	lock, err := postgres.LockServer(ctx, address, cfg.PostgresPasswordFile)

	if cfg.PostgresDirectURL == "" && errors.Is(err, postgres.ErrPooled) {
		log.WarnContext(ctx, "secrets unavailable behind a pooler: set AFAKT_POSTGRES_DIRECT_URL")

		return noLock{memoryLock{}}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("AFAKT_POSTGRES_DIRECT_URL, else AFAKT_POSTGRES_URL: %w", err)
	}

	return lock, nil
}

// startSecrets wires the database records and audit log into the secrets service
// and runs Recover before the server serves requests. Store failures are warned
// and do not stop the server; a lost lock or broken audit log is fatal. Without
// the lock, an orphaned value looks like one that another server is creating,
// so such a server leaves it. Secrets are unavailable if the database can't say its
// deployment ID, because no other name keeps its values apart from another server's.
func startSecrets(
	ctx context.Context, log *slog.Logger, sql postgres.Store,
	lock port.ServerLock, values port.SecretValueStore,
) (*secrets.Service, error) {
	deployment, err := sql.DeploymentID(ctx)
	// ast-grep-ignore: fault-handling-002 -- The server can show records but won't grant secret values.
	if err != nil {
		log.ErrorContext(ctx, "secrets unavailable: the database didn't give its ID", "error", err)

		return secrets.New(sql, values, sql, noLock{memoryLock{}}, log, ""), nil
	}

	service := secrets.New(sql, values, sql, lock, log, deployment)
	if _, none := lock.(noLock); none {
		return service, nil
	}

	err = service.Recover(ctx)
	if errors.Is(err, port.ErrServerLockLost) || errors.Is(err, secrets.ErrAuditUnavailable) {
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
		secret.CodexLogin:           codexlogin.Provider{},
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

	store, err := files.TrustedPath(cfg.Folders.Store, host.Owner)
	if errors.Is(err, files.ErrUnsafe) {
		err = fmt.Errorf("%w: %w", err, secrets.ErrOpenFolder)
	}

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
	ctx context.Context, cancel context.CancelFunc, lock port.ServerLock,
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
