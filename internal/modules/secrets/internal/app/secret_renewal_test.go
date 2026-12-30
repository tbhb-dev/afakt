// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/ownership"
)

const oldSignIn = `{"token":{"access_token":"old-a","refresh_token":"old-r",` +
	`"expiry":"2000-01-01T00:00:00Z"},"unified":true}`

type renewalCase struct {
	state                      secrets.State
	before, after, lockAt      int
	atStop, version            uint64
	move, read, refresh, again error
}

func TestRenewalRecovery(t *testing.T) {
	t.Parallel()

	for _, test := range map[string]renewalCase{
		"lost reply":    {secrets.Ready, 1, 1, 0, 2, 2, errDown, nil, nil, nil},
		"unreadable":    {secrets.Ready, 1, 1, 0, 2, 2, errDown, errDown, errDown, nil},
		"already saved": {secrets.Ready, 2, 1, 0, 2, 2, nil, nil, nil, nil},
		"tombstone":     {secrets.Deleted, 2, 2, 0, 1, 1, nil, nil, secrets.ErrNotFound, secrets.ErrNotFound},
		"lost lock":     {secrets.Ready, 1, 1, 4, 1, 2, nil, nil, ownership.ErrServerLockLost, nil},
	} {
		synctest.Test(t, test.check)
	}
}

func (test renewalCase) check(t *testing.T) {
	t.Helper()

	ctx, fix, homes := t.Context(), newFixture(), new(fakeHomes)
	fix.database.moveErr, fix.database.afterMove, fix.lock.after = test.move, test.read, test.lockAt

	var record secrets.Secret

	record.ID, record.Type, record.State, record.Version = "agy", secrets.AgyLogin, test.state, 1
	fix.database.records[record.ID] = record

	for i, value := range [][]byte{item(secrets.AgyLogin, oldSignIn), item(secrets.AgyLogin, madeUp)}[:test.before] {
		_, _ = fix.values.Put(ctx, domain.Key("d1", record.ID, uint64(i+1)), value)
	}

	var calls int

	vendor := provider(func(context.Context) error {
		calls++

		// The replacement arrives after the provider's 45 seconds.
		time.Sleep(time.Minute)

		return nil
	})
	providers := oneProv(vendor)
	providers[secrets.AgyLogin] = vendor
	creator := app.NewCreator(fix.service, providers, homes, nil)

	leaving, cancel := context.WithTimeout(ctx, time.Nanosecond)
	defer cancel()

	_ = creator.Refresh(leaving, record.ID, 1)

	err := creator.Refresh(ctx, record.ID, 1)
	if !errors.Is(err, test.refresh) || (homes.active.Load() != 0) != (test.read != nil) {
		t.Fatalf("renewal error=%v, homes=%d", err, homes.active.Load())
	}

	stopping, stop := context.WithTimeout(ctx, time.Second)
	defer stop()

	stopErr := creator.Shutdown(stopping)
	if stopErr != nil || fix.database.records[record.ID].Version != test.atStop {
		t.Fatalf("shutdown=%v, version=%d", stopErr, fix.database.records[record.ID].Version)
	}

	fix.database.readErr, fix.lock.after = nil, 0
	err = app.NewCreator(fix.service, providers, homes, nil).Refresh(ctx, record.ID, 1)
	record.Version = test.version

	if got := fix.database.records[record.ID]; got != record ||
		!errors.Is(err, test.again) || calls != 2-test.before || homes.active.Load() != 0 {
		t.Fatalf("version=%d, state=%s, renewals=%d, homes=%d, error=%v",
			got.Version, got.State, calls, homes.active.Load(), err)
	}

	fix.check(t, test.after)
}

// lateValues writes the second version of the agy sign-in 36 hours after its Put has failed.
type lateValues struct {
	app.ValueStore

	writes int
}

func (v *lateValues) Put(ctx context.Context, key string, value []byte) (<-chan struct{}, error) {
	if key != domain.Key("d1", "agy", 2) {
		done, err := v.ValueStore.Put(ctx, key, value)

		return done, errors.Join(err)
	}

	v.writes++

	settled, item := make(chan struct{}), bytes.Clone(value)

	go func() {
		defer close(settled)

		time.Sleep(36 * time.Hour)

		_, _ = v.ValueStore.Put(context.WithoutCancel(ctx), key, item)
	}()

	return settled, &secrets.PutPendingError{Err: errDown}
}

// addSignIn adds an agy sign-in that has expired.
func (fix fixture) addSignIn(t *testing.T) secrets.Secret {
	t.Helper()

	var record secrets.Secret

	record.ID, record.Type, record.State, record.Version = "agy", secrets.AgyLogin, secrets.Ready, 1
	fix.database.records[record.ID] = record

	_, err := fix.values.Put(
		t.Context(),
		domain.Key("d1", record.ID, 1),
		item(record.Type, oldSignIn),
	)
	if err != nil {
		t.Fatal(err)
	}

	return record
}

// A server that creates no secrets, and has working folders for vendors' tools, renews no
// sign-in: it makes no home and starts no tool.
func TestRenewalRefused(t *testing.T) {
	t.Parallel()

	fix, homes, calls := newFixture(), new(fakeHomes), 0
	record := fix.addSignIn(t)
	vendor := provider(func(context.Context) error {
		calls++

		return nil
	})
	providers := oneProv(vendor)
	providers[secrets.AgyLogin] = vendor
	creator := app.NewCreator(fix.service, providers, homes, secrets.ErrPostgres)

	err := creator.Refresh(t.Context(), record.ID, 1)
	if !errors.Is(err, secrets.ErrPostgres) || homes.made.Load() != 0 || calls != 0 {
		t.Errorf("renewal = %v, %d homes made, %d tool calls", err, homes.made.Load(), calls)
	}
}

// brokenValues fails its second List, which is the first one of a save.
type brokenValues struct {
	app.ValueStore

	lists int
}

func (v *brokenValues) List(ctx context.Context, prefix string) ([]string, error) {
	v.lists++
	if v.lists == 2 {
		return nil, errDown
	}

	keys, err := v.ValueStore.List(ctx, prefix)

	return keys, errors.Join(err)
}

// renewing has the fixture's parts, but these values and this vendor of sign-ins.
func (fix fixture) renewing(
	values app.ValueStore, homes *fakeHomes, vendor provider,
) (*app.Service, *app.Creator) {
	log := slog.New(slog.NewTextHandler(fix.output, nil))
	service := app.New(fix.database, values, fix.database, fix.lock, log, "d1")
	providers := oneProv(vendor)
	providers[secrets.AgyLogin] = vendor

	return service, app.NewCreator(service, providers, homes, nil)
}

// A save that fails is tried again after a minute, and not before. Without the lock, or
// after a cancel, nothing writes anymore.
func TestFailedSave(t *testing.T) {
	t.Parallel()

	for label, test := range map[string]struct {
		breaks func(fixture, *app.Creator) // Right before the save.
		want   error
		later  uint64 // The version after a minute.
	}{
		"the store fails": {func(fixture, *app.Creator) {}, errDown, 2},
		"the lock is lost": {
			func(fix fixture, _ *app.Creator) { fix.lock.err = ownership.ErrServerLockLost },
			ownership.ErrServerLockLost, 1,
		},
		"the renewal is cancelled": {
			func(_ fixture, creator *app.Creator) { creator.CancelRenewals() },
			context.Canceled, 1,
		},
	} {
		synctest.Test(t, func(t *testing.T) {
			fix, homes := newFixture(), new(fakeHomes)
			record := fix.addSignIn(t)

			var creator *app.Creator

			_, creator = fix.renewing(
				&brokenValues{fix.values, 0},
				homes,
				func(context.Context) error {
					test.breaks(fix, creator)

					return nil
				},
			)
			err := creator.Refresh(t.Context(), record.ID, 1)

			time.Sleep(59 * time.Second)
			synctest.Wait()

			waits := homes.active.Load() == 1 // Its home stays for as long as the renewal runs.

			time.Sleep(2 * time.Second)
			synctest.Wait()

			got := fix.database.records[record.ID].Version
			if !errors.Is(err, test.want) || got != test.later || waits != (got == 2) ||
				homes.active.Load() != 0 {
				t.Errorf("%s: %v, version %d, waited: %t, homes %d",
					label, err, got, waits, homes.active.Load())
			}

			fix.check(t, 1)
		})
	}
}

// While the write of a renewed sign-in hangs, the other secrets still work, the log says
// so, and nothing writes over the only replacement. Once the write has ended, the
// replacement is current, unless the renewal ended first.
func TestPendingRenewal(t *testing.T) {
	t.Parallel()

	for label, test := range map[string]struct {
		cancel  time.Duration
		version uint64
		items   int
	}{
		"the write ends first":   {48 * time.Hour, 2, 4},
		"the renewal ends first": {13 * time.Hour, 1, 5},
	} {
		synctest.Test(t, func(t *testing.T) {
			fix, homes := newFixture(), new(fakeHomes)
			other, addErr := fix.add(t, secrets.ClaudeCodeOAuthToken)

			record, late := fix.addSignIn(t), &lateValues{fix.values, 0}
			service, creator := fix.renewing(
				late,
				homes,
				func(context.Context) error { return nil },
			)

			defer time.AfterFunc(test.cancel, creator.CancelRenewals).Stop()

			for _, name := range []string{"at-once", "half-a-day-later"} {
				request := newReq([]byte(madeUpValue), true)
				request.Record.Name = name

				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				renewErr := creator.Refresh(ctx, record.ID, 1)
				_, grantErr := service.GrantForProfile(ctx, other.ID)
				_, createErr := creator.Create(ctx, request)

				cancel()

				err := errors.Join(addErr, grantErr, createErr)
				if err != nil || !errors.Is(renewErr, errDown) {
					t.Errorf("%s, %s: other secrets: %v, renewal: %v", label, name, err, renewErr)
				}

				time.Sleep(12 * time.Hour)
			}

			// The replacement's temporary home stays for as long as the renewal runs.
			runs := homes.active.Load() != 0

			time.Sleep(12 * time.Hour)
			synctest.Wait()

			got := fix.database.records[record.ID].Version
			if got != test.version || late.writes != 1 || runs != (got == 2) ||
				!strings.Contains(fix.output.String(), "sign-in-not-renewed") {
				t.Errorf("%s: version %d, %d writes, a day later the renewal runs: %t, log %q",
					label, got, late.writes, runs, fix.output)
			}

			fix.check(t, test.items)
		})
	}
}
