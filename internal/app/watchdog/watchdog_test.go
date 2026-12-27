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

// The service's name, and the server's newest stack dump.
const server, dump = "server", "server-dump-20261224T050000Z.txt"

// Steps of a check.
const (
	ask, paused, unlock = "ask", "paused?", "unlock"
	saveSilent          = "save silent"
	saveRestarted       = "save restarted"
	saveHangs           = "save hangs"
	requestDump         = "dump"
	restart             = "restart"
)

var errPath = errors.New(folder + " is broken")

// No log may have it.
const folder = "/private/folder"

// world is everything around a check, for a server that hangs. It writes down the steps.
type world struct {
	last     domain.Record
	busy     error     // What Lock fails with.
	unread   error     // What Load fails with.
	full     error     // What Save fails with.
	answers  int       // The process that answers.
	closed   bool      // Whether the server's port is closed.
	identity string    // Of any process.
	gone     error     // What Identity fails with.
	paused   bool      // Whether something has stopped the process.
	service  int       // The service's process.
	unknown  error     // What Process fails with.
	refuses  error     // What RequestDump and Restart fail with.
	dumped   time.Time // When the server wrote its newest dump.
	lookups  int       // How often the check asked for the service's process.
	stuck    bool      // Whether the service manager answers only once the time is up.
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

	return w.answers, w.closed
}

func (w *world) Identity(context.Context, int) (string, error) { return w.identity, w.gone }

func (w *world) Paused(context.Context, int) bool {
	w.step(paused)

	return w.paused
}

func (w *world) Process(ctx context.Context, _ string) (int, error) {
	w.lookups++

	if w.stuck {
		<-ctx.Done()

		return 0, context.DeadlineExceeded
	}

	return w.service, w.unknown
}

// A later end would make the gap to the next check too long for a third miss.
func (w *world) RequestDump(ctx context.Context, name string, process int) error {
	if name != server || process != pid || !within(ctx, 10*time.Second) {
		w.step("wrong")
	}

	w.step(requestDump)

	return w.refuses
}

func (w *world) Restart(ctx context.Context, name string) error {
	if name != server || !within(ctx, 40*time.Second) {
		w.step("wrong")
	}

	w.step(restart)

	return w.refuses
}

func within(ctx context.Context, limit time.Duration) bool {
	end, ok := ctx.Deadline()

	return ok && time.Until(end) <= limit
}

func (w *world) Newest(_ context.Context, since time.Time) string {
	if w.dumped.After(since) {
		return dump
	}

	return ""
}

func (w *world) step(name string) { w.steps = append(w.steps, name) }

func (w *world) check(ctx context.Context) (string, error) {
	var log strings.Builder

	err := watchdog.Check{
		Name: server, Server: w, Service: w, Record: w, Dumps: w,
		Log: slog.New(slog.NewJSONHandler(&log, nil)),
	}.Run(ctx)

	return log.String(), err
}

// again does the next check, with the record that the last one left. It returns its steps.
func (w *world) again(t *testing.T) ([]string, string, error) {
	t.Helper()

	w.last, w.steps = w.saved, nil
	log, err := w.check(t.Context())

	return w.steps, log, err
}

// missed returns the world after a number of missed answers.
func missed(misses int) *world {
	now := time.Now().UTC()

	var around world

	around.identity, around.service = "seven", pid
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
		{1, nil, []string{ask, paused, saveSilent, requestDump, unlock}},
		{2, nil, []string{ask, paused, saveRestarted, restart, unlock}},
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

	unsaved, unknown := missed(0), missed(0)
	unsaved.full = &domain.RecordError{Reason: reason, Damaged: false, Err: errPath}
	unknown.full = errPath

	for want, around := range map[string]*world{reason: unsaved, "unknown": unknown} {
		log, err := around.check(t.Context())
		if err == nil || !strings.Contains(log, `"error":"`+want+`"`) ||
			strings.Contains(log, folder) {
			t.Errorf("an unsaved record: %v, want the reason %q\n%s", err, want, log)
		}
	}
}

// After a damaged record, nobody knows when the last restart was. So the next hour has none,
// even if the server answers in between.
func TestDamagedRecord(t *testing.T) {
	t.Parallel()

	around := missed(2)
	around.unread = &domain.RecordError{Reason: "no state", Damaged: true, Err: errPath}

	log, err := around.check(t.Context())
	if err != nil || !strings.Contains(log, `"event":"record-damaged","error":"no state"}`) ||
		around.saved.State != domain.Down ||
		time.Since(around.saved.RestartedAt) > time.Minute {
		t.Errorf("a damaged record: %v, saved %+v\n%s", err, around.saved, log)
	}

	around.unread = nil

	for _, next := range []struct {
		answers int
		state   domain.State
	}{{pid, domain.Answers}, {0, domain.Silent}, {0, domain.Silent}, {0, domain.Hangs}} {
		around.answers = next.answers

		steps, _, err := around.again(t)
		if err != nil || around.saved.State != next.state || slices.Contains(steps, restart) {
			t.Errorf("after it: %q, saved %+v, want %q: %v", steps, around.saved, next.state, err)
		}
	}
}

// A record that's there but can't be read ends the check, before it could cause a restart.
func TestUnreadable(t *testing.T) {
	t.Parallel()

	unread := missed(2)
	unread.unread = os.ErrPermission

	_, err := unread.check(t.Context())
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

		want := []string{ask, paused, saveRestarted, saveHangs, unlock}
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

// Only a change gets into the log. The second miss in a row asks for a dump, and the third
// one restarts the server. The second time, it hangs within the hour.
func TestHang(t *testing.T) {
	t.Parallel()

	const answered, requested = `"INFO","msg":"the server's state changed","event":"server-answers",`,
		`"INFO","msg":"asked the server for a stack dump","event":"dump-requested","process.pid":7}`

	changed := func(state, before, last string) string {
		return `"WARN","msg":"the server's state changed","event":"server-` + state +
			`","afakt.server.previous_state":"` + before +
			`","process.pid":7,"afakt.server.answered_at":"2000-01-01T00:0` + last + `Z"}`
	}

	synctest.Test(t, func(t *testing.T) {
		around := missed(0) // Nothing is saved before the first check.

		for number, test := range []struct {
			answers int
			step    string // The one that changes something outside.
			log     []string
		}{
			{pid, "", []string{answered + `"afakt.server.previous_state":"","process.pid":7,` +
				`"afakt.server.answered_at":"2000-01-01T00:00:00Z"}`}},
			{pid, "", nil},
			{0, "", []string{changed("silent", "answers", "0:15")}},
			{0, requestDump, []string{requested}},
			{pid, "", []string{answered + `"afakt.server.previous_state":"silent","process.pid":7,` +
				`"afakt.server.answered_at":"2000-01-01T00:01:00Z"}`}},
			{0, "", []string{changed("silent", "answers", "1:00")}},
			{0, requestDump, []string{requested}},
			{0, restart, []string{
				`"WARN","msg":"the server hangs","event":"server-hung","process.pid":7,` +
					`"afakt.server.answered_at":"2000-01-01T00:01:00Z",` +
					`"afakt.server.dump":"missing",` +
					`"afakt.server.dump_folder":"the one in --folder"}`,
				changed("restarted", "silent", "1:00"),
			}},
			{0, "", []string{changed("silent", "restarted", "1:00")}},
			{0, requestDump, []string{requested}},
			{0, "", []string{changed("hangs", "silent", "1:00")}},
			{0, "", nil},
		} {
			around.answers = test.answers
			steps, log, err := around.again(t)

			// Each line starts with its time.
			entries := make([]string, 0, len(test.log))
			for line := range strings.Lines(log) {
				_, entry, _ := strings.Cut(strings.TrimSpace(line), `,"level":`)
				entries = append(entries, entry)
			}

			outside := strings.Join(slices.DeleteFunc(steps, func(step string) bool {
				return step == ask || step == paused || step == unlock ||
					strings.HasPrefix(step, "save ")
			}), ", ")
			if err != nil || outside != test.step || !slices.Equal(entries, test.log) {
				t.Errorf("check %d: %v, %q outside, want %q\n%q\nwant\n%q",
					number, err, outside, test.step, entries, test.log)
			}

			time.Sleep(15 * time.Second)
		}
	})
}

// A process that's stopped, gone or replaced never counts as a server that hangs, and
// neither does one that has closed its port to end.
func TestDown(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		change func(*world)
		state  domain.State
		steps  []string
	}{
		"closed":      {func(w *world) { w.closed = true }, domain.Down, []string{ask}},
		"ended":       {func(w *world) { w.gone = os.ErrProcessDone }, domain.Down, []string{ask}},
		"replaced":    {func(w *world) { w.identity = "nine" }, domain.Down, []string{ask}},
		"no identity": {func(w *world) { w.gone = errPath }, domain.Down, []string{ask}},
		"stopped":     {func(w *world) { w.paused = true }, domain.Paused, []string{ask, paused}},
		"ended right after its answer": {
			func(w *world) { w.answers, w.gone = pid, os.ErrProcessDone }, domain.Down, []string{ask},
		},
	} {
		around := missed(2)
		test.change(around)

		_, err := around.check(t.Context())
		want := slices.Concat(test.steps, []string{"save " + string(test.state), unlock})

		if err != nil || !slices.Equal(around.steps, want) || around.saved.Misses != 0 {
			t.Errorf("%s: %q, want %q, saved %+v: %v", name, around.steps, want, around.saved, err)
		}

		for range 3 { // It stays that way, without a word.
			steps, log, err := around.again(t)
			if err != nil || log != "" || !slices.Equal(steps, want) {
				t.Errorf("%s, again: %q, want %q: %v\n%s", name, steps, want, err, log)
			}
		}
	}
}

// Another process never gets the restart. Without one, the hour isn't used up.
func TestNoRestart(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*world){
		"another process": func(w *world) { w.service = pid + 1 },
		"no process":      func(w *world) { w.service = 0 },
		"unknown":         func(w *world) { w.unknown = errors.ErrUnsupported },
	} {
		around := missed(2)
		change(around)

		log, err := around.check(t.Context())
		if err == nil || strings.Contains(log, "server-restarted") ||
			!slices.Equal(around.steps, []string{ask, paused, saveRestarted, saveHangs, unlock}) {
			t.Errorf("%s: %q, %v\n%s", name, around.steps, err, log)
		}

		around.service, around.unknown = pid, nil

		steps, _, err := around.again(t)
		if err != nil || !slices.Contains(steps, restart) {
			t.Errorf("%s, the next check: %q, %v", name, steps, err)
		}
	}
}

// A restart that failed uses the hour up, because nobody knows how far it got.
func TestRestartFails(t *testing.T) {
	t.Parallel()

	around := missed(2)
	around.refuses = errors.ErrUnsupported

	log, err := around.check(t.Context())
	if !errors.Is(err, errors.ErrUnsupported) || strings.Contains(log, "server-restarted") ||
		!slices.Equal(around.steps, []string{ask, paused, saveRestarted, restart, unlock}) {
		t.Errorf("a restart that failed: %q, %v\n%s", around.steps, err, log)
	}

	around.refuses = nil

	for _, want := range [][]string{
		{ask, paused, saveSilent, unlock},
		{ask, paused, saveSilent, requestDump, unlock},
		{ask, paused, saveHangs, unlock},
		{ask, paused, saveHangs, unlock},
	} {
		steps, _, err := around.again(t)
		if err != nil || !slices.Equal(steps, want) {
			t.Errorf("after it: %q, want %q: %v", steps, want, err)
		}
	}
}

// The second miss asks only the process that hangs for a dump, and the third one restarts
// it even if that failed. The log then names the dump that came after the last answer.
func TestDump(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		change      func(*world)
		calls       bool
		event, dump string
	}{
		"written": {func(*world) {}, true, "dump-requested", dump},
		"from before": {
			func(w *world) { w.dumped = w.last.AnsweredAt.Add(-time.Hour) },
			true, "dump-requested", "missing",
		},
		"refused": {func(w *world) { w.refuses = io.EOF }, true, "dump-request-failed", dump},
		"another process": {
			func(w *world) { w.service = pid + 1 }, false, "dump-request-failed", dump,
		},
	} {
		around := missed(1)
		around.dumped = around.last.AnsweredAt.Add(time.Second)
		test.change(around)

		log, err := around.check(t.Context())
		if err != nil || slices.Contains(around.steps, requestDump) != test.calls ||
			slices.Contains(around.steps, "wrong") ||
			!strings.Contains(log, `"event":"`+test.event+`","process.pid":7`) {
			t.Errorf("%s: %q, %v\n%s", name, around.steps, err, log)
		}

		around.service, around.refuses = pid, nil

		steps, log, err := around.again(t)
		if err != nil ||
			!slices.Equal(steps, []string{ask, paused, saveRestarted, restart, unlock}) ||
			!strings.Contains(log, `"afakt.server.dump":"`+test.dump+
				`","afakt.server.dump_folder":"the one in --folder"`) {
			t.Errorf("%s, the third miss: %q, %v\n%s", name, steps, err, log)
		}
	}
}

// A check without its record says what it saw. It didn't restart anything, so it doesn't
// say that either.
func TestUnsaved(t *testing.T) {
	t.Parallel()

	for misses, state := range []domain.State{domain.Silent, domain.Silent, domain.Hangs} {
		around := missed(misses)
		around.full = &domain.RecordError{Reason: "no room", Damaged: false, Err: errPath}

		log, err := around.check(t.Context())
		_, entry, _ := strings.Cut(log, `,"level":`)
		want := `"WARN","msg":"couldn't save the record","event":"record-not-saved",` +
			`"afakt.server.state":"` + string(state) + `","process.pid":7,"error":"no room"}` + "\n"

		if !errors.Is(err, errPath) || entry != want || around.lookups > 0 ||
			slices.Contains(around.steps, requestDump) || slices.Contains(around.steps, restart) {
			t.Errorf("after %d misses: %q, %v\n%s", misses, around.steps, err, log)
		}
	}
}
