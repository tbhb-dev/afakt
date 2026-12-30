// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

// named is a database that has the ID d1, or fails to give it.
type named struct {
	*database

	err error
}

func (n named) DeploymentID(context.Context) (string, error) { return "d1", n.err }

// orphan leaves a value that a crash left after its audit entry and before its record.
// With explained unset, the audit log doesn't know the value.
func orphan(t *testing.T, fix fixture, explained bool) {
	t.Helper()

	id := secrets.NewID(time.Now(), idbytes.New())
	if explained {
		fix.database.entries = append(fix.database.entries, created(id))
	}

	_, err := fix.values.Put(t.Context(), domain.Key("d1", id, 1), []byte(madeUpValue))
	if err != nil {
		t.Fatal(err)
	}
}

// startCase is what a start finds, what it does, and what it leaves.
type startCase struct {
	explained bool  // The audit log knows the value of a crash.
	storeErr  error // The store of values fails.
	lockErr   error // The lock is lost.
	logErr    error // The audit log fails.
	sole      bool  // No other server uses the database.
	wantErr   error
	wantKeys  int
	wantLog   string
	wantCalls int // Of Held.
}

func TestStart(t *testing.T) {
	t.Parallel()

	cases := map[string]startCase{
		"deletes what a crash left": {true, nil, nil, nil, true, nil, 0, "", 2},
		"keeps what the log can't explain": {
			false, nil, nil, nil, true, nil, 1, "kept a secret value", 1,
		},
		"warns if the store is away": {
			true, secrets.ErrSecretStoreUnavailable, nil, nil, true, nil, 1,
			"secret recovery incomplete", 0,
		},
		"without the lock, leaves it": {true, nil, nil, nil, false, nil, 1, "", 0},
		"refuses a lost lock": {
			true, nil, ownership.ErrServerLockLost, nil, true,
			ownership.ErrServerLockLost, 1, "", 1,
		},
		"refuses a broken log": {
			false, nil, nil, errDown, true, secrets.ErrAuditUnavailable, 1, "", 1,
		},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			checkStart(t, test)
		})
	}
}

func checkStart(t *testing.T, test startCase) {
	t.Helper()

	fix := newFixture()
	orphan(t, fix, test.explained)
	fix.values.Fail(test.storeErr)
	fix.lock.err, fix.database.logErr = test.lockErr, test.logErr

	log := slog.New(slog.NewTextHandler(fix.output, nil))
	service, err := app.Start(
		t.Context(), log, named{fix.database, nil}, fix.lock, test.sole, fix.values,
	)

	if !errors.Is(err, test.wantErr) || (service == nil) != (test.wantErr != nil) {
		t.Errorf("Start() = %v, %v, want %v", service, err, test.wantErr)
	}

	if !strings.Contains(fix.output.String(), test.wantLog) || fix.lock.calls != test.wantCalls {
		t.Errorf("log %s, %d calls of Held, want %q and %d",
			fix.output, fix.lock.calls, test.wantLog, test.wantCalls)
	}

	fix.values.Fail(nil)
	fix.check(t, test.wantKeys, err)
}

// Without the ID of its database, a server can show records but grants no value, and it
// never asks the lock that it was given.
func TestStartWithoutDeploymentID(t *testing.T) {
	t.Parallel()

	fix := newFixture()
	orphan(t, fix, true)

	log := slog.New(slog.NewTextHandler(fix.output, nil))

	service, err := app.Start(
		t.Context(), log, named{fix.database, errDown}, fix.lock, true, fix.values,
	)
	if err != nil || service == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	_, err = service.GrantForProfile(t.Context(), secrets.NewID(time.Now(), idbytes.New()))
	if !errors.Is(err, secrets.ErrSecretStoreUnavailable) ||
		!strings.Contains(fix.output.String(), "secrets unavailable") || fix.lock.calls != 0 {
		t.Errorf("without an ID: %v, log %s, %d calls of Held", err, fix.output, fix.lock.calls)
	}

	fix.check(t, 1, err)
}

// A server that never had the lock of its database grants no value, though it has the
// record, and answers before it asks the database or the store of values.
func TestNoLockMeansUnavailable(t *testing.T) {
	t.Parallel()

	fix := newFixture()

	kept, err := fix.add(t, secrets.ClaudeCodeOAuthToken)
	if err != nil {
		t.Fatal(err)
	}

	service, err := app.Start(
		t.Context(),
		slog.New(slog.DiscardHandler),
		named{fix.database, nil},
		ownership.Unavailable{},
		false,
		fix.values,
	)
	if err != nil || service == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	// A grant that reached the database or the store before it asked for the lock would
	// fail with this error.
	fix.values.Fail(errDown)
	fix.database.readErr, fix.database.listErr = errDown, errDown

	_, forModels := service.GrantModelRequests(t.Context(), kept.ID, "launch")
	_, forProfile := service.GrantForProfile(t.Context(), kept.ID)
	_, forImage := service.GrantImagePull(t.Context(), kept.ProjectID)

	for _, err := range []error{forModels, forProfile, forImage} {
		if !errors.Is(err, secrets.ErrSecretStoreUnavailable) || errors.Is(err, errDown) {
			t.Errorf("grant without the lock = %v, want unavailable", err)
		}
	}
}
