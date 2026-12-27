// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package watchdog_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/app/watchdog"
	domain "go.tbhb.dev/afakt/internal/domain/watchdog"
)

// The process that answered last. Its identity is "seven".
const pid = 7

// Steps of a check.
const (
	ask, paused, unlock = "ask", "paused?", "unlock"
	saveSilent          = "save silent"
	saveRestarted       = "save restarted"
)

var errPath = errors.New(folder + " is broken")

// No log may have it.
const folder = "/private/folder"

// world is everything around a check, for a server that hangs. It writes down the steps.
type world struct {
	last     domain.Record
	busy     error  // What Lock fails with.
	unread   error  // What Load fails with.
	full     error  // What Save fails with.
	answers  int    // The process that answers.
	identity string // Of any process.
	stuck    bool   // Whether the service manager answers only once the time is up.
	steps    []string
	saved    domain.Record
}

func (w *world) Lock(context.Context) error { return w.busy }

func (w *world) Unlock(context.Context) { w.step(unlock) }

func (w *world) Load(context.Context) (domain.Record, error) { return w.last, w.unread }

func (w *world) Save(_ context.Context, record domain.Record) error {
	w.step("save " + string(record.State))
	w.saved = record

	return w.full
}

func (w *world) Ask(context.Context) (int, bool) {
	w.step(ask)

	return w.answers, false
}

func (w *world) Identity(context.Context, int) (string, error) { return w.identity, nil }

func (w *world) Paused(context.Context, int) bool {
	w.step(paused)

	return false
}

func (w *world) Process(ctx context.Context, _ string) (int, error) {
	if w.stuck {
		<-ctx.Done()

		return 0, context.DeadlineExceeded
	}

	return pid, nil
}

func (w *world) RequestDump(context.Context, string, int) error {
	w.step("dump")

	return nil
}

func (w *world) Restart(context.Context, string) error {
	w.step("restart")

	return nil
}

func (*world) Newest(context.Context, time.Time) string { return "" }

func (w *world) step(name string) { w.steps = append(w.steps, name) }

func (w *world) check(ctx context.Context) (string, error) {
	var log strings.Builder

	err := watchdog.Check{
		Name: "server", Server: w, Service: w, Record: w, Dumps: w,
		Log: slog.New(slog.NewJSONHandler(&log, nil)),
	}.Run(ctx)

	return log.String(), err
}

// missed returns the world after a number of missed answers.
func missed(misses int) *world {
	now := time.Now().UTC()

	var around world

	around.identity = "seven"
	around.last = domain.Record{
		State: domain.Silent, PID: pid, Process: "seven", Misses: misses,
		CheckedAt: now, AnsweredAt: now, RestartedAt: time.Time{},
	}

	return &around
}

// The record always comes before what it stands for. A restart without one could come
// again within the hour.
func TestOrder(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		misses int
		full   error
		steps  []string
	}{
		{0, nil, []string{ask, paused, saveSilent, unlock}},
		{1, nil, []string{ask, paused, saveSilent, "dump", unlock}},
		{2, nil, []string{ask, paused, saveRestarted, "restart", unlock}},
		{1, io.ErrShortWrite, []string{ask, paused, saveSilent, unlock}},
		{2, io.ErrShortWrite, []string{ask, paused, saveRestarted, unlock}},
	} {
		around := missed(test.misses)
		around.full = test.full

		_, err := around.check(t.Context())
		if !errors.Is(err, test.full) || !slices.Equal(around.steps, test.steps) {
			t.Errorf("after %d misses: %q, want %q: %v", test.misses, around.steps, test.steps, err)
		}
	}
}

// A check that a signal cut short says nothing about the server.
func TestCancelBeforeSave(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	around := missed(2)

	_, err := around.check(ctx)
	if !errors.Is(err, context.Canceled) ||
		!slices.Equal(around.steps, []string{ask, paused, unlock}) {
		t.Errorf("a check that was cut short: %q, %v", around.steps, err)
	}
}

// The log has the reason of a failure, and never its text, because that names files.
func TestReasons(t *testing.T) {
	t.Parallel()

	const reason = "no room"

	failure := &domain.RecordError{Reason: reason, Damaged: true, Err: errPath}

	unread, unsaved, unknown := missed(2), missed(0), missed(0)
	unread.unread, unsaved.full, unknown.full = failure, failure, errPath

	log, err := unread.check(t.Context())
	if err != nil || !strings.Contains(log, `"event":"record-damaged","error":"`+reason+`"`) ||
		time.Since(unread.saved.RestartedAt) > time.Minute {
		t.Errorf("a damaged record: %v, saved %+v\n%s", err, unread.saved, log)
	}

	for want, around := range map[string]*world{reason: unsaved, "unknown": unknown} {
		log, err = around.check(t.Context())
		if err == nil || !strings.Contains(log, `"error":"`+want+`"`) ||
			strings.Contains(log, folder) {
			t.Errorf("an unsaved record: %v, want the reason %q\n%s", err, want, log)
		}
	}

	// One that's there but can't be read ends the check, before it could cause a restart.
	unread = missed(2)
	unread.unread = os.ErrPermission

	_, err = unread.check(t.Context())
	if !errors.Is(err, os.ErrPermission) || !slices.Equal(unread.steps, []string{unlock}) {
		t.Errorf("a record that nobody can read: %q, %v", unread.steps, err)
	}
}

func TestBusy(t *testing.T) {
	t.Parallel()

	around := missed(2)
	around.busy = domain.ErrBusy

	log, err := around.check(t.Context())
	if err != nil || log != "" || around.steps != nil {
		t.Errorf("while another check runs: %q, %v\n%s", around.steps, err, log)
	}

	around.busy = os.ErrPermission

	_, err = around.check(t.Context())
	if !errors.Is(err, os.ErrPermission) || around.steps != nil {
		t.Errorf("without the lock: %q, %v", around.steps, err)
	}
}

// A new process of the server answers.
func TestReplacementAnswers(t *testing.T) {
	t.Parallel()

	around := missed(2)
	around.answers, around.identity = pid+1, "eight"

	_, err := around.check(t.Context())
	if err != nil || around.saved.State != domain.Answers || around.saved.Misses != 0 ||
		around.saved.PID != pid+1 || around.saved.Process != "eight" {
		t.Errorf("after an answer: %+v, %v", around.saved, err)
	}
}

// Another process has the ID now, so the one that answered has ended.
func TestChangedSilentPID(t *testing.T) {
	t.Parallel()

	around := missed(2)
	around.identity = "another"

	_, err := around.check(t.Context())
	if err != nil || !slices.Equal(around.steps, []string{ask, "save down", unlock}) {
		t.Errorf("%q, %v", around.steps, err)
	}
}

// The service manager doesn't answer, so nothing was restarted, and the next check may
// still do it.
func TestLookupTimeoutRestoresAndPersists(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		around, start := missed(2), time.Now()
		around.stuck = true

		log, err := around.check(t.Context())
		if took := time.Since(start); !errors.Is(err, context.DeadlineExceeded) ||
			took != 40*time.Second || strings.Contains(log, "server-restarted") {
			t.Errorf("after %v: %v\n%s", took, err, log)
		}

		want := []string{ask, paused, saveRestarted, "save hangs", unlock}
		if !slices.Equal(around.steps, want) || !around.saved.RestartedAt.IsZero() {
			t.Errorf("%q, saved %+v", around.steps, around.saved)
		}

		around.last = around.saved
		around.stuck = false

		_, err = around.check(t.Context())
		if err != nil || around.saved.State != domain.Restarted {
			t.Errorf("the next check: %+v, %v", around.saved, err)
		}
	})
}
