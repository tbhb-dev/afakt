// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package ownership takes the locks that keep a second server off the folder and
// the database of this one.
package ownership

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	domain "go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/domain/port"
)

var errSharedFolder = errors.New(
	"a second server needs its own AFAKT_STORAGE_ASSETS, port, and server.socket",
)

// Lock is one server's sole hold on a folder or a database. It also ends when the
// server's process does.
type Lock interface {
	// Held asks whether the server still holds the lock. After it has answered
	// with ErrServerLockLost, it never returns nil again.
	Held(ctx context.Context) error
	// Release frees the lock. Releasing twice succeeds.
	Release(ctx context.Context) error
}

// Locker takes one lock without waiting. It also returns the path of the lock's
// file, or "" for a lock without one.
type Locker interface {
	Take(ctx context.Context) (Lock, string, error)
}

// Memory takes and is the lock of a server without a folder, which no other process
// shares.
type Memory struct{}

// Take can't fail, because there's nothing to share.
//
//nolint:ireturn // Take has to match Locker, also without a folder.
func (m Memory) Take(context.Context) (Lock, string, error) { return m, "", nil }

// Held always succeeds.
func (Memory) Held(context.Context) error { return nil }

// Release has nothing to free.
func (Memory) Release(context.Context) error { return nil }

// None stands for the lock of a server that reaches PostgreSQL only through a
// pooler, or that can't name its secrets. Whatever needs the lock is unavailable.
type None struct{}

// Held always fails, but never with ErrServerLockLost, because nothing was lost.
func (None) Held(context.Context) error { return port.ErrSecretStoreUnavailable }

// Release has nothing to free.
func (None) Release(context.Context) error { return nil }

// Hold is what a server holds while it runs.
type Hold struct {
	// Authority is the lock of the server's database, or None.
	Authority Lock
	// File is the path of the lock file for the server's folder, or "" without one.
	File string
	// Sole says that no other server uses the database. Without it, Authority is None.
	Sole bool

	taken []Lock // In the order in which Take took them.
}

// Release frees the locks, the last one first. It does so even after ctx has ended.
func (h Hold) Release(ctx context.Context) error {
	var err error

	for _, lock := range slices.Backward(h.taken) {
		err = errors.Join(err, lock.Release(context.WithoutCancel(ctx)))
	}

	return err
}

// Take takes the lock of the folder, and then the one of the database in PostgreSQL, so
// that a refused server reaches no database. Without a database there, the server's own
// one is in the folder and has the same lock. If the operator didn't name a direct
// address and the only one reaches a pooler, the server runs without that lock.
func Take(
	ctx context.Context, log *slog.Logger, folder, database Locker, direct bool,
) (Hold, error) {
	var none Hold

	first, file, err := folder.Take(ctx)
	if errors.Is(err, domain.ErrServerRunning) {
		return none, fmt.Errorf("%w: %w", err, errSharedFolder)
	}

	if err != nil {
		return none, fmt.Errorf("%w", err)
	}

	hold := Hold{Authority: first, File: file, Sole: true, taken: []Lock{first}}
	if database == nil {
		return hold, nil
	}

	second, _, err := database.Take(ctx)
	if !direct && errors.Is(err, domain.ErrPooled) {
		log.WarnContext(ctx, "secrets unavailable behind a pooler: set AFAKT_POSTGRES_DIRECT_URL")

		hold.Authority, hold.Sole = None{}, false

		return hold, nil
	}

	if err != nil {
		_ = hold.Release(ctx)

		return none, fmt.Errorf("AFAKT_POSTGRES_DIRECT_URL, else AFAKT_POSTGRES_URL: %w", err)
	}

	hold.Authority, hold.taken = second, append(hold.taken, second)

	return hold, nil
}
