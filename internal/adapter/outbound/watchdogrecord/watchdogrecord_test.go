// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package watchdogrecord_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/watchdogrecord"
	"go.tbhb.dev/afakt/internal/domain/watchdog"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

// The time of the check is up. The record has to work all the same.
func TestRecord(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	folder := t.TempDir()
	record, other := watchdogrecord.New(folder), watchdogrecord.New(folder)
	locked, busy := record.Lock(ctx), other.Lock(ctx)

	var none watchdog.Record

	first, err := record.Load(ctx)
	if locked != nil || !errors.Is(busy, watchdog.ErrBusy) || err != nil ||
		first != none {
		t.Fatalf("without a check: %+v, %v, %v, and a second one: %v", first, locked, err, busy)
	}

	now := time.Date(2026, 12, 26, 5, 0, 0, 7, time.UTC)
	want := watchdog.Record{
		State: watchdog.Hangs, PID: 7, Process: "seven", Misses: 3,
		CheckedAt: now, AnsweredAt: now.Add(-time.Minute), RestartedAt: now.Add(-time.Hour),
	}

	err = record.Save(ctx, want)

	record.Unlock(ctx)

	err = errors.Join(err, other.Lock(ctx))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Unlock(ctx)

	got, err := other.Load(ctx)
	if err != nil || got != want {
		t.Errorf("the next check has %+v, want %+v: %v", got, want, err)
	}
}

func TestDamaged(t *testing.T) {
	t.Parallel()

	var none watchdog.Record

	for text, reason := range map[string]string{
		"{": "unexpected end of JSON input", "null": "it has no state", "{}": "it has no state",
	} {
		folder := t.TempDir()

		err := os.WriteFile(filepath.Join(folder, "watchdog.json"), []byte(text), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		got, err := watchdogrecord.New(folder).Load(t.Context())

		failure, ok := errors.AsType[*watchdog.RecordError](err)
		if !ok || !failure.Damaged || failure.Reason != reason || got != none {
			t.Errorf("the record %s: %+v, %+v", text, got, err)
		}
	}
}

// Nothing can read or replace a folder with files in it.
func TestFailures(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()

	err := os.MkdirAll(filepath.Join(folder, "watchdog.json", "more"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	var none watchdog.Record

	record := watchdogrecord.New(folder)

	_, unread := record.Load(t.Context())
	if _, ok := errors.AsType[*watchdog.RecordError](unread); unread == nil || ok {
		t.Errorf("a record that nobody can read: %v", unread)
	}

	failure, ok := errors.AsType[*watchdog.RecordError](
		record.Save(t.Context(), none),
	)
	if !ok || failure.Damaged || failure.Reason == "" || strings.Contains(failure.Reason, folder) {
		t.Errorf("a record that nobody can replace: %+v", failure)
	}

	err = watchdogrecord.New(filepath.Join(folder, "missing")).Lock(t.Context())
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("without the folder: %v", err)
	}
}

// readOnly takes away the right to write to the folder, until the test ends.
func readOnly(t *testing.T, folder string) {
	t.Helper()
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) }) //nolint:gosec // Only its owner opens it.

	err := os.Chmod(folder, 0o500) //nolint:gosec // The test needs a folder without write access.
	if err != nil || os.WriteFile(filepath.Join(folder, "probe"), nil, 0o600) == nil {
		t.Skipf("this user or system can still write to the folder: %v", err)
	}
}

// The earlier record stays, and the reason is the system's.
func TestUnwritableFolder(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	record := watchdogrecord.New(folder)

	var first, next watchdog.Record

	first.State, next.State = watchdog.Answers, watchdog.Silent

	err := errors.Join(record.Lock(t.Context()), record.Save(t.Context(), first))
	if err != nil {
		t.Fatal(err)
	}

	record.Unlock(t.Context())
	readOnly(t, folder)

	err = record.Lock(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer record.Unlock(t.Context())

	err = record.Save(t.Context(), next)

	failure, ok := errors.AsType[*watchdog.RecordError](err)
	if !ok || failure.Damaged || failure.Reason != syscall.EACCES.Error() ||
		!errors.Is(err, os.ErrPermission) {
		t.Errorf("a folder that nobody can write to: %+v", err)
	}

	kept, err := record.Load(t.Context())
	if left := leftovers(folder); err != nil || kept != first || len(left) > 0 {
		t.Errorf("the record is %+v, want %+v: %v, and left %q", kept, first, err, left)
	}
}

// Another program may still write a file that's an hour old. A check deletes only older
// ones, and only while it has the lock. Any lock keeps it out, also one that others can
// share.
func TestExactlyOneHourLeftover(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()

	synctest.Test(t, func(t *testing.T) {
		old, young := filepath.Join(folder, ".new-1"), filepath.Join(folder, ".new-2")
		hour := time.Now().Add(-time.Hour)
		before := hour.Add(-time.Second)

		err := errors.Join(atomicfile.Create(old), atomicfile.Create(young),
			os.Chtimes(old, before, before), os.Chtimes(young, hour, hour),
			atomicfile.Create(filepath.Join(folder, "watchdog.json.lock")))
		if err != nil {
			t.Fatal(err)
		}

		lock, err := host.New().TryLock(filepath.Join(folder, "watchdog.json.lock"), files.Shared)
		if err != nil {
			t.Fatal(err)
		}

		record := watchdogrecord.New(folder)
		busy, kept := record.Lock(t.Context()), leftovers(folder)
		err = errors.Join(lock.Unlock(), record.Lock(t.Context()))

		if !errors.Is(busy, watchdog.ErrBusy) || !slices.Equal(kept, []string{old, young}) {
			t.Errorf("while another check runs: %v, left %q", busy, kept)
		}

		if left := leftovers(folder); err != nil || !slices.Equal(left, []string{young}) {
			t.Errorf("%v, left %q", err, left)
		}

		record.Unlock(t.Context())
	})
}

func leftovers(folder string) []string {
	paths, _ := filepath.Glob(filepath.Join(folder, ".new-*"))

	return paths
}
