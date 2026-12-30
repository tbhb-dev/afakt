// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

var errAway = errors.New("the server is away")

// The messages about a start, and the events of a test.
const (
	sentEnd    = "end"
	goesAway   = "away"
	cantWrite  = "can't write"
	stuckClean = "stuck"
	firstStart = "start-0"
)

// row is one claimed start on the stand-in server.
type row struct {
	outcome, ended *workloads.Result
	marker         bool
	messages       []string
}

// standInServer keeps the server's rules for claimed starts: it takes messages
// only of the run whose report it has saved, the first outcome and the first end
// of a start stay, and a complete report without a claimed start loses it.
type standInServer struct {
	mu     sync.Mutex
	rows   map[string]*row
	run    int64
	away   bool
	lose   int // How many answers get lost.
	broken []string
	// hold, if set, runs before the server takes a message.
	hold func(ctx context.Context, startID string) error
}

func newStandIn(starts ...workloads.Folder) *standInServer {
	server := &standInServer{
		mu: sync.Mutex{}, rows: map[string]*row{}, run: 0, away: false, lose: 0, broken: nil,
		hold: nil,
	}
	for _, start := range starts {
		server.rows[start.StartID] = &row{outcome: nil, ended: nil, marker: false, messages: nil}
	}

	return server
}

func (s *standInServer) Report(
	_ context.Context,
	report workloads.Report,
) (workloads.Answer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var answer workloads.Answer

	if s.away {
		return answer, errAway
	}

	s.run = report.Run
	answer.Control = 1

	for id, start := range s.rows {
		listed := slices.ContainsFunc(report.Starts, func(entry workloads.StartReport) bool {
			return entry.ID == id
		})
		if report.Complete && !listed && start.ended == nil {
			s.broken = append(s.broken, id+" left out before its end")
		}
	}

	return answer, nil
}

func (s *standInServer) Outcome(ctx context.Context, report workloads.OutcomeReport) error {
	return s.take(ctx, report.Claim, func(start *row) {
		start.messages = append(start.messages, "outcome")
		s.same(report.StartID, start.outcome, report.Result)

		if start.outcome == nil && start.ended == nil {
			start.outcome = &report.Result
		}
	})
}

func (s *standInServer) End(ctx context.Context, report workloads.EndReport) error {
	return s.take(ctx, report.Claim, func(start *row) {
		start.messages = append(start.messages, sentEnd)
		s.same(report.StartID, start.outcome, report.Result)
		s.same(report.StartID, start.ended, report.Result)

		if start.ended == nil {
			start.ended, start.marker = &report.Result, report.CreationMarker
		}
	})
}

func (s *standInServer) set(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	change()
}

// look returns what the server has of the first start, while the worker may
// still run.
func (s *standInServer) look() row {
	s.mu.Lock()
	defer s.mu.Unlock()

	var found row
	if known := s.rows[firstStart]; known != nil {
		found = *known
		found.messages = slices.Clone(known.messages)
	}

	return found
}

// take applies one message about a start, and may lose the answer.
func (s *standInServer) take(
	ctx context.Context, claim workloads.Claim, apply func(*row),
) error {
	s.mu.Lock()
	hold := s.hold
	s.mu.Unlock()

	if hold != nil {
		err := hold(ctx, claim.StartID)
		if err != nil {
			return err
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	start := s.rows[claim.StartID]

	switch {
	case s.away:
		return errAway
	case start == nil:
		return workloads.RefusalError{Answer: "not-found"}
	case claim.Run != s.run || claim.Reservation != 1:
		return workloads.RefusalError{Answer: "end-not-accepted"}
	}

	apply(start)

	if s.lose > 0 {
		s.lose--

		return errAway
	}

	return nil
}

// same notes a message that doesn't say what an earlier one did.
func (s *standInServer) same(id string, first *workloads.Result, next workloads.Result) {
	if first != nil && !reflect.DeepEqual(*first, next) {
		s.broken = append(s.broken, fmt.Sprintf("%s: %+v, and then %+v", id, *first, next))
	}
}

// disksOf has the folders of these starts.
func disksOf(starts ...workloads.Folder) *disks {
	made := new(disks)
	made.starts = starts

	return made
}

// running is a start whose supervisor runs its command.
func running(number int) workloads.Folder {
	start := folder(number)
	start.Held, start.Marker, start.StartedAt = true, true, time.Unix(int64(number), 0).UTC()

	return start
}

// change alters the folder of one start.
func (d *disks) change(number int, alter func(*workloads.Folder)) {
	d.set(func() { alter(&d.starts[number]) })
}

func (d *disks) look(number int) workloads.Folder {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.starts[number]
}

// exits has the command of a running start end with code.
func exits(code int) func(*workloads.Folder) {
	return func(start *workloads.Folder) {
		start.ExitCode, start.FinishedAt = &code, start.StartedAt.Add(time.Minute)
	}
}

// ends has the supervisor of a start end, with its virtual machine.
func ends(start *workloads.Folder) { start.Held, start.Gone = false, true }

// worker is a run of the worker's program, which a test can end.
type runningWorker struct {
	cancel context.CancelFunc
	done   chan struct{}
	lines  *strings.Builder
}

// startWorker runs a worker with these folders that reports to server, as the
// given run of its program.
func startWorker(t *testing.T, run int64, folders Folders, server *standInServer) runningWorker {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	started := runningWorker{cancel: cancel, done: make(chan struct{}), lines: new(strings.Builder)}

	reporter := serving().reporter()
	reporter.Platform, reporter.Folders = onLinux, folders
	reporter.Hypervisor = hypervisorOf(onLinux)
	reporter.Sender, reporter.Ends = server, server
	reporter.Open = func(context.Context) (*Identity, error) {
		return &Identity{
			ID:    workerID,
			Run:   run,
			Renew: nil,
			Close: func() error { return nil },
		}, nil
	}

	go func() {
		defer close(started.done)

		reporter.Run(ctx, slog.New(slog.NewTextHandler(started.lines, nil)))
	}()

	return started
}

func (w runningWorker) stop() {
	w.cancel()
	<-w.done
}

// Safety: a stop recorded after a loss can't change the result a restarted worker sends.
func TestRecoveryKeepsRecordedLoss(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		folders := disksOf(running(0))
		server := newStandIn(folders.starts...)
		worker := startWorker(t, 1, folders, server)

		synctest.Wait()
		worker.stop()

		finished := time.Now()

		folders.change(0, func(start *workloads.Folder) {
			ends(start)
			start.FinishedAt = finished
			start.Cause = &workloads.Cause{
				Reason: workloads.StoppedReason, At: finished.Add(time.Second), Grace: 0,
			}
		})

		restarted := startWorker(t, 2, folders, server)

		time.Sleep(2 * glance)
		restarted.stop()

		result := server.look().ended
		if result == nil || result.Reason != workloads.LostReason || result.ExitCode != nil ||
			!result.FinishedAt.Equal(finished) {
			t.Fatalf("end after restart: %+v", result)
		}

		t.Log("the restarted worker reported lost with the stored finish time and no exit code")
	})
}

// Liveness: a server that's away for an hour gets the end within 70 seconds of
// its return, and the start stays in the reports until then.
func TestServerAway(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		folders := disksOf(running(0))
		server := newStandIn(folders.starts...)
		run := startWorker(t, 1, folders, server)

		time.Sleep(time.Minute)
		server.set(func() { server.away = true })
		folders.change(0, exits(3))
		folders.change(0, ends)
		time.Sleep(time.Hour)

		listed := folders.look(0).Listed()

		server.set(func() { server.away = false })
		time.Sleep(longestPause + interval)

		ended := server.look().ended
		if !listed || ended == nil || *ended.ExitCode != 3 || folders.look(0).Listed() ||
			len(server.broken) != 0 {
			t.Errorf("listed %t, then %+v, %v", listed, ended, server.broken)
		}

		run.stop()
	})
}

// Safety: the outcome goes out alone while the virtual machine isn't proven
// gone, once, and the end only after that proof.
func TestOutcomeBeforeProof(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		folders := disksOf(running(0))
		stuck := true
		folders.clean = func(context.Context, workloads.Folder) error {
			var held bool

			folders.set(func() { held = stuck })

			if held {
				return errUnreadable
			}

			folders.change(0, ends)

			return nil
		}
		server := newStandIn(folders.starts...)
		run := startWorker(t, 1, folders, server)

		folders.change(0, exits(0))
		folders.change(0, func(start *workloads.Folder) { start.Held = false })
		time.Sleep(time.Hour)

		early := server.look().messages

		folders.set(func() { stuck = false })
		time.Sleep(longestPause + glance)
		run.stop()

		claimed := server.look()
		if !slices.Equal(early, []string{"outcome"}) ||
			!slices.Equal(claimed.messages, []string{"outcome", sentEnd}) || !claimed.marker ||
			!strings.Contains(run.lines.String(), "virtual machine not proven gone") {
			t.Errorf("%v, then %v", early, claimed.messages)
		}
	})
}

// Liveness: neither twenty ends at once nor a new outcome wait behind a message
// that the server doesn't answer.
func TestNoWaiting(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		const count = 21

		folders := new(disks)

		for number := range count {
			start := running(number)
			if number > 0 {
				ends(&start)
			}

			folders.starts = append(folders.starts, start)
		}

		server := newStandIn(folders.starts...)

		var (
			waiting int
			most    int
		)

		server.hold = func(ctx context.Context, startID string) error {
			if startID == firstStart {
				return nil
			}

			server.set(func() { waiting++; most = max(most, waiting) })
			defer server.set(func() { waiting-- })

			<-ctx.Done()

			return ctx.Err()
		}
		run := startWorker(t, 1, folders, server)

		time.Sleep(time.Second)
		folders.change(0, exits(1))
		time.Sleep(glance + time.Second)

		var atOnce int

		server.set(func() { atOnce = most })

		outcome := server.look().outcome
		if atOnce != count-1 || outcome == nil {
			t.Errorf("%d ends at once, outcome %+v", atOnce, outcome)
		}

		run.stop()
	})
}

// Safety: a refusal is the last word: the worker stores it, sends nothing more,
// deletes nothing, and leaves the start out once its machine is gone.
func TestRefused(t *testing.T) {
	t.Parallel()

	for name, gone := range map[string]bool{"its end": true, "its outcome": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) { checkRefused(t, gone) })
		})
	}
}

func checkRefused(t *testing.T, gone bool) {
	t.Helper()

	start := running(0)
	exits(3)(&start)

	if gone {
		ends(&start)
	}

	folders := disksOf(start)
	server := newStandIn() // It knows no start.

	var sends int

	server.hold = func(context.Context, string) error {
		sends++

		return nil
	}
	run := startWorker(t, 1, folders, server)

	time.Sleep(time.Hour)

	kept := folders.look(0)

	folders.change(0, ends)
	time.Sleep(time.Hour)
	run.stop()

	if sends != 1 || kept.Answer != "not-found" || kept.Listed() == gone ||
		folders.look(0).Listed() || len(folders.starts) != 1 {
		t.Errorf("%d messages, %+v", sends, kept)
	}
}

// Safety and liveness: a server's answer that isn't written down means the same
// message again, also after a restart of the worker.
func TestAnswerNotWritten(t *testing.T) {
	t.Parallel()

	for name, gone := range map[string]bool{"of an end": true, "of a refusal": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				start := running(0)
				exits(3)(&start)
				ends(&start)

				folders := disksOf(start)
				server := newStandIn(folders.starts...)

				if !gone {
					server = newStandIn()
				}

				var sends int

				server.hold = func(context.Context, string) error {
					sends++

					return nil
				}
				folders.answer = func(workloads.Folder, string) error { return errUnreadable }
				run := startWorker(t, 1, folders, server)

				time.Sleep(time.Minute)
				run.stop()

				before, listed := sends, folders.look(0).Listed()

				folders.set(func() { folders.answer = nil })

				run = startWorker(t, 2, folders, server)

				time.Sleep(time.Minute)
				run.stop()

				if before < 2 || !listed || sends != before+1 || folders.look(0).Listed() ||
					len(server.broken) != 0 {
					t.Errorf("%d then %d messages, %v", before, sends, server.broken)
				}
			})
		})
	}
}

// event is one thing that happens to a worker.
type event struct {
	what  string
	start int
	wait  time.Duration
}

const startCount = 3

func drawEvents(run *rapid.T) []event {
	kinds := []string{
		"exit", "kill", sentEnd, goesAway, "back", "lose an answer", stuckClean, "free",
		cantWrite, "can write", "restart",
	}

	return rapid.SliceOfN(rapid.Custom(func(run *rapid.T) event {
		return event{
			what:  rapid.SampledFrom(kinds).Draw(run, "what"),
			start: rapid.IntRange(0, startCount-1).Draw(run, "start"),
			wait:  time.Duration(rapid.IntRange(0, 90).Draw(run, "wait")) * time.Second,
		}
	}), 0, 30).Draw(run, "events")
}

// world is a worker with its folders and its server.
type world struct {
	folders       *disks
	server        *standInServer
	stuck, broken bool
	runs          int64
	worker        runningWorker
}

func newWorld(t *testing.T) *world {
	t.Helper()

	var made world

	made.folders = new(disks)
	for number := range startCount {
		made.folders.starts = append(made.folders.starts, running(number))
	}

	made.server = newStandIn(made.folders.starts...)
	made.folders.clean = func(_ context.Context, start workloads.Folder) error {
		var stuck bool

		made.folders.set(func() { stuck = made.stuck })

		if stuck {
			return errUnreadable
		}

		for number := range startCount {
			if made.folders.look(number).Dir == start.Dir {
				made.folders.change(number, ends)
			}
		}

		return nil
	}
	made.folders.answer = func(workloads.Folder, string) error {
		if made.broken {
			return errUnreadable
		}

		return nil
	}
	made.restart(t)

	return &made
}

func (w *world) restart(t *testing.T) {
	t.Helper()

	if w.runs > 0 {
		w.worker.stop()
	}

	w.runs++
	w.worker = startWorker(t, w.runs, w.folders, w.server)
}

func (w *world) happen(t *testing.T, what event) {
	t.Helper()

	switch what.what {
	case "exit":
		w.exit(what.start)
	case "kill": // The supervisor dies, and leaves its boot files.
		w.folders.change(what.start, func(start *workloads.Folder) { start.Held = false })
	case sentEnd: // The supervisor ends, and nothing of it stays.
		w.folders.change(what.start, ends)
	case goesAway, "back":
		w.server.set(func() { w.server.away = what.what == goesAway })
	case "lose an answer":
		w.server.set(func() { w.server.lose++ })
	case "restart":
		w.restart(t)
	default:
		w.fault(what.what)
	}

	time.Sleep(what.wait)
}

// exit has the command of a start end, if it still runs.
func (w *world) exit(number int) {
	start := w.folders.look(number)
	if start.Held && start.ExitCode == nil {
		w.folders.change(number, exits(number))
	}
}

// fault starts or ends a fault of the worker's own folders.
func (w *world) fault(what string) {
	w.folders.set(func() {
		switch what {
		case stuckClean, "free":
			w.stuck = what == stuckClean
		default:
			w.broken = what == cantWrite
		}
	})
}

// heal ends every supervisor, takes away every fault, and gives the worker time.
func (w *world) heal() {
	w.folders.set(func() { w.stuck, w.broken = false, false })
	w.server.set(func() { w.server.away, w.server.lose = false, 0 })

	for number := range startCount {
		w.folders.change(number, func(start *workloads.Folder) { start.Held = false })
	}

	time.Sleep(5 * time.Minute)
	w.worker.stop()
}

// Safety and liveness, against a server that keeps the rules of claimed starts:
// each end arrives, none says something else than an earlier message of its
// start, and no start leaves the reports before the server has taken its end.
func TestEveryEndArrives(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		events := drawEvents(run)

		var made *world

		synctest.Test(t, func(t *testing.T) {
			made = newWorld(t)

			for _, what := range events {
				made.happen(t, what)
			}

			made.heal()
		})

		if len(made.server.broken) != 0 {
			run.Fatalf("%v", made.server.broken)
		}

		for number := range startCount {
			start := made.folders.look(number)

			claimed := made.server.rows[start.StartID]
			if claimed.ended == nil || start.Answer != domain.EndedAnswer || start.Listed() {
				run.Fatalf("%s didn't end: %+v, %+v", start.StartID, claimed, start)
			}
		}
	})
}
