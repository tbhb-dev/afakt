// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package ownership_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/app/ownership"
	domain "go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/domain/port"
)

var errAway = errors.New("no answer")

const directName = "AFAKT_POSTGRES_DIRECT_URL"

// events are the calls to the locks, in order.
type events []string

// locker gives out a lock, or fails with err. It's also that lock.
type locker struct {
	name string
	err  error
	log  *events
}

//nolint:ireturn // The test's locker has to match Locker.
func (l locker) Take(context.Context) (ownership.Lock, string, error) {
	*l.log = append(*l.log, "take "+l.name)
	if l.err != nil {
		return nil, "", l.err
	}

	return l, l.name + ".lock", nil
}

func (locker) Held(context.Context) error { return nil }

func (l locker) Release(ctx context.Context) error {
	if ctx.Err() != nil {
		return errAway // As a database does when the context has ended.
	}

	*l.log = append(*l.log, "release "+l.name)

	return nil
}

// takeCase is a start of a server, with what each locker answers.
type takeCase struct {
	folder, database error
	builtIn, direct  bool
	wantErr          error
	wantText         string // In the error.
	sole, warned     bool
	want             events
}

// run takes the locks, ends the server's context, and frees them, as a stop does.
func (c takeCase) run(t *testing.T) {
	t.Helper()

	var (
		got      events
		logged   strings.Builder
		database ownership.Locker
	)

	if !c.builtIn {
		database = locker{"database", c.database, &got}
	}

	ctx, stop := context.WithCancel(t.Context())
	hold, err := ownership.Take(ctx, slog.New(slog.NewTextHandler(&logged, nil)),
		locker{"folder", c.folder, &got}, database, c.direct)

	stop()

	if !errors.Is(err, c.wantErr) || !strings.Contains(fmt.Sprint(err), c.wantText) {
		t.Errorf("Take() = %v, want %v with %q", err, c.wantErr, c.wantText)
	}

	if err == nil && hold.File != "folder.lock" {
		t.Errorf("File = %q", hold.File)
	}

	err = hold.Release(ctx)
	if err != nil {
		t.Errorf("Release() = %v", err)
	}

	if hold.Sole != c.sole || strings.Contains(logged.String(), directName) != c.warned {
		t.Errorf("Sole = %t, log %s", hold.Sole, &logged)
	}

	if !slices.Equal(got, c.want) {
		t.Errorf("calls %q, want %q", got, c.want)
	}
}

func TestTake(t *testing.T) {
	t.Parallel()

	const (
		takeFolder, takeDatabase = "take folder", "take database"
		freeFolder, freeDatabase = "release folder", "release database"
	)

	running := fmt.Errorf("%w: another one", domain.ErrServerRunning)
	pooled := fmt.Errorf("lock server: %w", domain.ErrPooled)

	for name, test := range map[string]takeCase{
		"built-in database": {
			nil, nil, true, false, nil, "", true, false, events{takeFolder, freeFolder},
		},
		"both": {
			nil, nil, false, false, nil, "", true, false,
			events{takeFolder, takeDatabase, freeDatabase, freeFolder},
		},
		"folder in use": {
			running, nil, false, false, domain.ErrServerRunning,
			"another one: a second server needs its own AFAKT_STORAGE_ASSETS", false, false,
			events{takeFolder},
		},
		"folder fails": {
			errAway, nil, false, false, errAway, "no answer", false, false, events{takeFolder},
		},
		"database in use": {
			nil, running, false, false, domain.ErrServerRunning, directName, false, false,
			events{takeFolder, takeDatabase, freeFolder},
		},
		"only address is a pooler": {
			nil, pooled, false, false, nil, "", false, true,
			events{takeFolder, takeDatabase, freeFolder},
		},
		"direct address is a pooler": {
			nil, pooled, false, true, domain.ErrPooled, directName, false, false,
			events{takeFolder, takeDatabase, freeFolder},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			test.run(t)
		})
	}
}

// A server without a lock on its database never says that it lost one, because that
// would stop it.
func TestPooledHasNoAuthority(t *testing.T) {
	t.Parallel()

	var calls events

	hold, err := ownership.Take(t.Context(), slog.New(slog.DiscardHandler), ownership.Memory{},
		locker{"database", domain.ErrPooled, &calls}, false)
	if err != nil {
		t.Fatal(err)
	}

	err = hold.Authority.Held(t.Context())
	if !errors.Is(err, port.ErrSecretStoreUnavailable) || errors.Is(err, domain.ErrServerLockLost) {
		t.Errorf("Held() = %v, want only unavailable", err)
	}
}

func TestMemory(t *testing.T) {
	t.Parallel()

	hold, err := ownership.Take(
		t.Context(), slog.New(slog.DiscardHandler), ownership.Memory{}, nil, false,
	)
	if err != nil {
		t.Fatal(err)
	}

	err = errors.Join(hold.Authority.Held(t.Context()), hold.Release(t.Context()))
	if err != nil || !hold.Sole || hold.File != "" {
		t.Errorf("hold %+v: %v", hold, err)
	}
}
