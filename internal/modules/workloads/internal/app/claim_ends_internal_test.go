// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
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

// The messages about an instance, and the events of a test.
const (
	sentEnd       = "end"
	goesAway      = "away"
	cantWrite     = "can't write"
	stuckClean    = "stuck"
	firstInstance = "instance-0"
)

// row is one claimed instance on the stand-in server.
type row struct {
	outcome, ended *workloads.Result
	marker         bool
	messages       []string
}

// standInServer keeps the server's rules for claimed instances: it takes messages
// only of the run whose report it has saved, the first outcome and the first end
// of an instance stay, and a complete report without a claimed instance loses it.
type standInServer struct {
	mu     sync.Mutex
	rows   map[string]*row
	run    int64
	away   bool
	lose   int // How many answers get lost.
	broken []string
	// hold, if set, runs before the server takes a message.
	hold func(ctx context.Context, instanceID string) error
}

func newStandIn(instances ...workloads.Folder) *standInServer {
	server := &standInServer{
		mu: sync.Mutex{}, rows: map[string]*row{}, run: 0, away: false, lose: 0, broken: nil,
		hold: nil,
	}
	for _, instance := range instances {
		server.rows[instance.InstanceID] = &row{
			outcome:  nil,
			ended:    nil,
			marker:   false,
			messages: nil,
		}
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

	for id, instance := range s.rows {
		listed := slices.ContainsFunc(report.Instances, func(entry workloads.InstanceReport) bool {
			return entry.ID == id
		})
		if report.Complete && !listed && instance.ended == nil {
			s.broken = append(s.broken, id+" left out before its end")
		}
	}

	return answer, nil
}

func (s *standInServer) Outcome(ctx context.Context, report workloads.OutcomeReport) error {
	return s.take(ctx, report.Claim, func(instance *row) {
		instance.messages = append(instance.messages, "outcome")
		s.same(report.InstanceID, instance.outcome, report.Result)

		if instance.outcome == nil && instance.ended == nil {
			instance.outcome = &report.Result
		}
	})
}

func (s *standInServer) End(ctx context.Context, report workloads.EndReport) error {
	return s.take(ctx, report.Claim, func(instance *row) {
		instance.messages = append(instance.messages, sentEnd)
		if instance.outcome != nil {
			outcome := report.Result
			outcome.Stdout, outcome.Stderr = instance.outcome.Stdout, instance.outcome.Stderr
			s.same(report.InstanceID, instance.outcome, outcome)
		}

		s.same(report.InstanceID, instance.ended, report.Result)

		if instance.ended == nil {
			instance.ended, instance.marker = &report.Result, report.CreationMarker
		}
	})
}

func (*standInServer) StorePatch(context.Context, workloads.PatchUpload, io.Reader) error {
	return errWorkerFixture
}

func (*standInServer) AppendOutput(
	context.Context, workloads.OutputPart, io.Reader,
) (workloads.OutputAnswer, error) {
	return workloads.OutputAnswer{}, errWorkerFixture
}

func (s *standInServer) set(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	change()
}

// look returns what the server has of the first instance, while the worker may
// still run.
func (s *standInServer) look() row {
	s.mu.Lock()
	defer s.mu.Unlock()

	var found row
	if known := s.rows[firstInstance]; known != nil {
		found = *known
		found.messages = slices.Clone(known.messages)
	}

	return found
}

// take applies one message about an instance, and may lose the answer.
func (s *standInServer) take(
	ctx context.Context, claim workloads.Claim, apply func(*row),
) error {
	s.mu.Lock()
	hold := s.hold
	s.mu.Unlock()

	if hold != nil {
		err := hold(ctx, claim.InstanceID)
		if err != nil {
			return err
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	instance := s.rows[claim.InstanceID]

	switch {
	case s.away:
		return errAway
	case instance == nil:
		return workloads.RefusalError{Answer: "not-found"}
	case claim.Run != s.run || claim.Reservation != 1:
		return workloads.RefusalError{Answer: "end-not-accepted"}
	}

	apply(instance)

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

// disksOf has the folders of these instances.
func disksOf(instances ...workloads.Folder) *disks {
	made := new(disks)
	made.instances = instances

	return made
}

// running is an instance whose supervisor runs its command.
func running(number int) workloads.Folder {
	instance := folder(number)
	instance.Held, instance.Marker, instance.StartedAt = true, true, time.Unix(int64(number), 0).
		UTC()

	return instance
}

// change alters the folder of one instance.
func (d *disks) change(number int, alter func(*workloads.Folder)) {
	d.set(func() { alter(&d.instances[number]) })
}

func (d *disks) look(number int) workloads.Folder {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.instances[number]
}

// exits has the command of a running instance end with code.
func exits(code int) func(*workloads.Folder) {
	return func(instance *workloads.Folder) {
		instance.ExitCode, instance.FinishedAt = &code, instance.StartedAt.Add(time.Minute)
	}
}

// ends has the supervisor of an instance end, with its virtual machine.
func ends(instance *workloads.Folder) { instance.Held, instance.Gone = false, true }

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
		return &Identity{Run: run, Close: func() error { return nil }}, nil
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

// Liveness: a server that's away for an hour gets the end within 70 seconds of
// its return, and the instance stays in the reports until then.
func TestServerAway(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		folders := disksOf(running(0))
		server := newStandIn(folders.instances...)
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
		server := newStandIn(folders.instances...)
		run := startWorker(t, 1, folders, server)

		folders.change(0, exits(0))
		folders.change(0, func(instance *workloads.Folder) { instance.Held = false })
		time.Sleep(time.Hour)

		early := server.look().messages

		folders.set(func() { stuck = false })
		time.Sleep(longestPause + glance)
		run.stop()

		claimed := server.look()
		if !slices.Equal(early, []string{"outcome"}) ||
			!slices.Equal(claimed.messages, []string{"outcome", sentEnd}) || !claimed.marker ||
			!strings.Contains(run.lines.String(), "dead instance not cleaned up") {
			t.Errorf("%v, then %v", early, claimed.messages)
		}
	})
}

// An ended instance is cleaned once, which releases the room of its disk.
func TestEndedInstanceCleanedOnce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		instance := running(0)
		ends(&instance)

		folders := disksOf(instance)
		run := startWorker(t, 1, folders, newStandIn(instance))

		time.Sleep(time.Hour)
		run.stop()

		if !slices.Equal(folders.cleaned, []string{instance.InstanceID}) {
			t.Errorf("cleaned %v", folders.cleaned)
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
			instance := running(number)
			if number > 0 {
				ends(&instance)
			}

			folders.instances = append(folders.instances, instance)
		}

		server := newStandIn(folders.instances...)

		var (
			waiting int
			most    int
		)

		server.hold = func(ctx context.Context, instanceID string) error {
			if instanceID == firstInstance {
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
// deletes nothing, and leaves the instance out once its machine is gone.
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

	instance := running(0)
	exits(3)(&instance)

	if gone {
		ends(&instance)
	}

	folders := disksOf(instance)
	server := newStandIn() // It knows no instance.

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
		folders.look(0).Listed() || len(folders.instances) != 1 {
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
				instance := running(0)
				exits(3)(&instance)
				ends(&instance)

				folders := disksOf(instance)
				server := newStandIn(folders.instances...)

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
	what     string
	instance int
	wait     time.Duration
}

const instanceCount = 3

func drawEvents(run *rapid.T) []event {
	kinds := []string{
		"exit", "kill", sentEnd, goesAway, "back", "lose an answer", stuckClean, "free",
		cantWrite, "can write", "restart",
	}

	return rapid.SliceOfN(rapid.Custom(func(run *rapid.T) event {
		return event{
			what:     rapid.SampledFrom(kinds).Draw(run, "what"),
			instance: rapid.IntRange(0, instanceCount-1).Draw(run, "instance"),
			wait:     time.Duration(rapid.IntRange(0, 90).Draw(run, "wait")) * time.Second,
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
	for number := range instanceCount {
		made.folders.instances = append(made.folders.instances, running(number))
	}

	made.server = newStandIn(made.folders.instances...)
	made.folders.clean = func(_ context.Context, instance workloads.Folder) error {
		var stuck bool

		made.folders.set(func() { stuck = made.stuck })

		if stuck {
			return errUnreadable
		}

		for number := range instanceCount {
			if made.folders.look(number).Dir == instance.Dir {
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
		w.exit(what.instance)
	case "kill": // The supervisor dies, and leaves its boot files.
		w.folders.change(what.instance, func(instance *workloads.Folder) { instance.Held = false })
	case sentEnd: // The supervisor ends, and nothing of it stays.
		w.folders.change(what.instance, ends)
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

// exit has the command of an instance end, if it still runs.
func (w *world) exit(number int) {
	instance := w.folders.look(number)
	if instance.Held && instance.ExitCode == nil {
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

	for number := range instanceCount {
		w.folders.change(number, func(instance *workloads.Folder) { instance.Held = false })
	}

	time.Sleep(5 * time.Minute)
	w.worker.stop()
}

// Safety and liveness, against a server that keeps the rules of claimed instances:
// each end arrives, none says something else than an earlier message of its
// instance, and no instance leaves the reports before the server has taken its end.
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

		for number := range instanceCount {
			instance := made.folders.look(number)

			claimed := made.server.rows[instance.InstanceID]
			if claimed.ended == nil || instance.Answer != domain.EndedAnswer || instance.Listed() {
				run.Fatalf("%s didn't end: %+v, %+v", instance.InstanceID, claimed, instance)
			}
		}
	})
}
