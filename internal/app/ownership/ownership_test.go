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
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/app/ownership"
	domain "go.tbhb.dev/afakt/internal/domain/ownership"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const interval = 15 * time.Second

var errAway = errors.New("no answer")

// events are the calls to the locks, in order.
type events []string

// lock is lost from the moment lostAt on, unless that's zero. Its answers take the time slow.
type lock struct {
	name   string
	lostAt time.Time
	slow   time.Duration
	log    *events
}

func (l lock) Held(context.Context) error {
	*l.log = append(*l.log, "ask "+l.name)

	time.Sleep(l.slow)

	if !l.lostAt.IsZero() && !time.Now().Before(l.lostAt) {
		return domain.ErrServerLockLost
	}

	return nil
}

func (l lock) Release() error {
	*l.log = append(*l.log, "release "+l.name)

	return nil
}

// acquire returns what takes the named lock. With an error, or without a lock to give, it
// returns that instead.
func acquire(log *events, name string, none bool, err error) ownership.Acquire {
	return func(context.Context) (ownership.Lock, string, error) {
		*log = append(*log, "take "+name)

		if none || err != nil {
			return nil, "", err
		}

		return lock{name, time.Time{}, 0, log}, name + ".lock", nil
	}
}

// part is what one of the two locks gives.
type part struct {
	none bool
	err  error
}

// taken is what Take gives, and what the lock then answers.
type taken struct {
	err  string
	held error
	sole bool
	path string
}

// take takes the locks, asks the one that it gets, and releases them. Without a database,
// the server has the built-in one, which has no lock of its own.
func take(
	t *testing.T, calls *events, folder part, database *part, namedDirect bool, log *slog.Logger,
) taken {
	t.Helper()

	var second ownership.Acquire
	if database != nil {
		second = acquire(calls, "database", database.none, database.err)
	}

	hold, release, err := ownership.Take(
		t.Context(), acquire(calls, "folder", folder.none, folder.err), second, namedDirect, log,
	)
	defer release()

	got := taken{"", nil, hold.Sole, hold.Path}
	if err != nil {
		got.err = err.Error()
	}

	if hold.Lock != nil {
		got.held = hold.Lock.Held(t.Context())
	}

	return got
}

// takeCase is what the two locks give, and what Take has to do with it.
type takeCase struct {
	folder      part
	database    *part
	namedDirect bool
	want        taken
	calls       events
	warnings    int
}

func checkTake(t *testing.T, test takeCase) {
	t.Helper()

	var (
		calls  events
		logged strings.Builder
	)

	log := slog.New(slog.NewTextHandler(&logged, nil))

	got := take(t, &calls, test.folder, test.database, test.namedDirect, log)
	if got != test.want {
		t.Errorf("Take() = %+v, want %+v", got, test.want)
	}

	if !slices.Equal(calls, test.calls) {
		t.Errorf("calls %q, want %q", calls, test.calls)
	}

	const warning = `level=WARN msg="secrets unavailable behind a pooler: ` +
		`set AFAKT_POSTGRES_DIRECT_URL"`
	if strings.Count(logged.String(), warning) != test.warnings {
		t.Errorf("log %q, want %d warnings", &logged, test.warnings)
	}
}

func TestTake(t *testing.T) {
	t.Parallel()

	const (
		takeFolder, takeDatabase     = "take folder", "take database"
		askFolder, askDatabase       = "ask folder", "ask database"
		releaseFolder, releaseSecond = "release folder", "release database"
		path                         = "folder.lock"
	)

	gives, none, fails := part{false, nil}, part{true, nil}, part{false, errAway}
	pooled := part{false, fmt.Errorf("lock: %w", domain.ErrPooled)}
	refused := func(why string) taken { return taken{why, nil, false, ""} }
	releases := events{takeFolder, takeDatabase, releaseFolder}

	for name, test := range map[string]takeCase{
		"built-in database": {
			gives, nil, false,
			taken{"", nil, true, path},
			events{takeFolder, askFolder, releaseFolder},
			0,
		},
		"both": {
			gives, &gives, false,
			taken{"", nil, true, path},
			events{takeFolder, takeDatabase, askDatabase, releaseSecond, releaseFolder},
			0,
		},
		"pooler": {
			gives, &pooled, false,
			taken{"", secret.ErrSecretStoreUnavailable, false, path},
			releases, 1,
		},
		"pooler at a named direct address": {
			gives, &pooled, true, refused("lock: " + domain.ErrPooled.Error()), releases, 0,
		},
		"no lock of the folder": {
			none, &gives, false, refused("the server's folder has no lock"), events{takeFolder}, 0,
		},
		"folder fails": {
			fails, &gives, false, refused(errAway.Error()), events{takeFolder}, 0,
		},
		"database fails": {gives, &fails, false, refused(errAway.Error()), releases, 0},
		"no lock of the database": {
			gives, &none, false, refused("the server's database has no lock"), releases, 0,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkTake(t, test)
		})
	}
}

// watch runs a watch of a lock that's lost after the time lostAfter, or never if that's
// zero, and whose answers take the time slow. The end of the watch comes after the time
// stopAfter. It returns how long the server kept going, the calls, and the loss.
func watch(t *testing.T, lostAfter, slow, stopAfter time.Duration) (time.Duration, events, error) {
	t.Helper()

	var (
		calls  events
		logged strings.Builder
		lostAt time.Time
	)

	start := time.Now()
	if lostAfter != 0 {
		lostAt = start.Add(lostAfter)
	}

	ran := time.Duration(0)
	hold := ownership.Hold{Lock: lock{"folder", lostAt, slow, &calls}, Path: "", Sole: true}
	stop := hold.Watch(t.Context(), func() {
		ran = time.Since(start)

		if !strings.Contains(logged.String(), "server lock lost") {
			t.Error("the log doesn't have the loss before the server stops")
		}

		calls = append(calls, "stop")
	}, interval, slog.New(slog.NewTextHandler(&logged, nil)))

	time.Sleep(stopAfter)

	err := stop()

	return ran, calls, err
}

func TestWatchLockStopsIdleServer(t *testing.T) {
	t.Parallel()

	const ask = "ask folder"

	synctest.Test(t, func(t *testing.T) {
		// Lost just after the first look, so the second one notices. Nothing asks again.
		ran, calls, err := watch(t, interval+time.Second, 0, 5*interval)
		if !errors.Is(err, domain.ErrServerLockLost) || ran != 2*interval {
			t.Errorf("watch() = %v after %v, want the loss after %v", err, ran, 2*interval)
		}

		if want := (events{ask, ask, "stop"}); !slices.Equal(calls, want) {
			t.Errorf("calls %q, want %q", calls, want)
		}
	})
}

func TestWatchLockEndsWithServer(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		_, calls, err := watch(t, 0, 0, 2*interval+time.Second)
		if err != nil || len(calls) != 2 {
			t.Errorf("a lock that stays: %v, calls %q", err, calls)
		}

		// A loss that nobody has asked about yet is none for a server that has stopped.
		_, calls, err = watch(t, time.Second, 0, 2*time.Second)
		if err != nil || len(calls) != 0 {
			t.Errorf("an early stop: %v, calls %q", err, calls)
		}

		// The end waits for an answer that's on its way.
		_, calls, err = watch(t, time.Second, 3*time.Second, interval+time.Second)
		if !errors.Is(err, domain.ErrServerLockLost) || !slices.Contains(calls, "stop") {
			t.Errorf("a late answer: %v, calls %q", err, calls)
		}
	})
}
