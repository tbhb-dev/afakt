// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package ownership keeps a second server off the folder and the database of this one.
package ownership

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// ErrUnavailable means that the server has no lock of its database, so whatever
// needs one can't run.
var ErrUnavailable = errors.New("server-lock-unavailable: this server has no lock of its database")

var (
	errNoLock         = errors.New("the server's folder has no lock")
	errNoDatabaseLock = errors.New("the server's database has no lock")
)

// Lock is one server's sole hold on a folder or a database. It also ends when the
// server's process does.
type Lock interface {
	// Held asks whether the server still holds the lock. After it has answered
	// with ErrServerLockLost, it never returns nil again.
	Held(ctx context.Context) error
	// Release frees the lock. Releasing twice succeeds.
	Release() error
}

// Acquired is the lock that an [Acquire] took.
type Acquired struct{ Lock }

// Acquire takes one lock without waiting, and returns it or an error. It also returns the
// path of the lock's file, or "" for a lock without one.
type Acquire func(ctx context.Context) (Acquired, string, error)

// Unavailable stands for the lock of a server that reaches PostgreSQL only through a
// pooler, or that can't name its secrets. Whatever needs the lock is unavailable.
type Unavailable struct{}

// Held always fails, but never with ErrServerLockLost, because nothing was lost.
func (Unavailable) Held(context.Context) error { return ErrUnavailable }

// Release has nothing to free.
func (Unavailable) Release() error { return nil }

// Hold is what a server holds while it runs.
type Hold struct {
	// Lock is the one of the server's database, or Unavailable.
	Lock Lock
	// Path is the lock file for the server's folder, or "" without a folder.
	Path string
	// Sole says that no other server uses the database. Without it, Lock is Unavailable.
	Sole bool
}

// Take takes the lock of the folder, and then the one of the database in PostgreSQL, so
// that a refused server reaches no database. The built-in database is in the folder and
// has the same lock, so database is nil for it. namedDirect says that the operator named
// a direct address for the database's lock. Without one, a server whose database fails
// with [ErrPooled] warns in log and runs without that lock. The function that
// Take returns releases both.
func Take(
	ctx context.Context, folder, database Acquire, namedDirect bool, log *slog.Logger,
) (Hold, func(), error) {
	var none Hold

	first, path, err := folder(ctx)
	if err != nil {
		return none, func() {}, errors.Join(err)
	}

	// Without this check, a mistake there would hand out secrets without a lock.
	if first.Lock == nil {
		return none, func() {}, errNoLock
	}

	release := func() { _ = first.Release() }
	if database == nil {
		return Hold{first.Lock, path, true}, release, nil
	}

	second, _, err := database(ctx)

	switch {
	case errors.Is(err, ErrPooled) && !namedDirect:
		log.WarnContext(ctx,
			"secrets unavailable behind a pooler: set AFAKT_POSTGRES_DIRECT_URL")

		return Hold{Unavailable{}, path, false}, release, nil
	case err != nil:
		release()

		return none, func() {}, errors.Join(err)
	case second.Lock == nil:
		release()

		return none, func() {}, errNoDatabaseLock
	}

	return Hold{second.Lock, path, true}, func() { _ = second.Release(); release() }, nil
}

// Watch asks at each interval whether the server still holds the lock, also when nothing
// else does. It calls onLoss at the first loss. The function that it returns ends the
// watch, waits for it, and returns the loss.
func (h Hold) Watch(
	ctx context.Context, onLoss func(), interval time.Duration, log *slog.Logger,
) func() error {
	ctx, stop := context.WithCancel(ctx)
	done := make(chan struct{})

	var lost error

	go func() {
		defer close(done)

		lost = h.untilLost(ctx, interval)
		if lost != nil {
			log.ErrorContext(ctx, "server lock lost", "error", lost)
			onLoss()
		}
	}()

	return func() error {
		stop()
		<-done

		return lost
	}
}

// untilLost returns nil once ctx ends.
func (h Hold) untilLost(ctx context.Context, interval time.Duration) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			err := h.Lock.Held(ctx)
			if err != nil {
				return errors.Join(err)
			}
		}
	}
}
