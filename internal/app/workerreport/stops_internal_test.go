// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerreport

import (
	"context"
	"log/slog"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// stopping answers reports as the server does: every pending stop is in each
// answer, and a lost answer loses them for that report only.
type stopping struct {
	noEnds

	stops []worker.Stop
	lose  bool
	acked []int64 // The control numbers that reports repeated.
}

type noEnds struct{}

func (noEnds) Outcome(context.Context, worker.OutcomeReport) error { return nil }
func (noEnds) End(context.Context, worker.EndReport) error         { return nil }

func (s *stopping) Report(_ context.Context, report worker.Report) (worker.Answer, error) {
	if report.Control != nil {
		s.acked = append(s.acked, *report.Control)
	}

	var answer worker.Answer

	if s.lose {
		return answer, errUnreadable
	}

	answer.Control, answer.Stops = int64(len(s.stops)), slices.Clone(s.stops)

	return answer, nil
}

func liveStart(number int) worker.Folder {
	start := folder(number)
	start.Held = true

	return start
}

func stopOf(start worker.Folder, reservation uint64) worker.Stop {
	return worker.Stop{
		StartID: start.StartID, Reservation: reservation, Number: 1,
		Reason: worker.RequestedStop, Grace: 30 * time.Second, Unknown: false,
	}
}

// storedStop says whether the cause is the stop that the server asked for.
func storedStop(cause *worker.Cause) bool {
	return cause != nil && cause.Reason == worker.StoppedReason && cause.Grace == 30*time.Second
}

// Safety: a report repeats an answer's number only once its stops are stored, and
// a stop with another reservation stops nothing.
func TestStopsStoredBeforeAcknowledged(t *testing.T) {
	t.Parallel()

	folders := disksOf(liveStart(1), liveStart(2))
	folders.caused = func() error { return errUnreadable }

	sender := &stopping{
		noEnds: noEnds{}, lose: false, acked: nil,
		stops: []worker.Stop{stopOf(liveStart(1), 1), stopOf(liveStart(2), 9)},
	}
	reporter := serving().reporter()
	reporter.Folders, reporter.Sender = folders, sender
	reporter.taken, reporter.Room = new(taken), openRoom{}
	boot := new(delivery)
	boot.Reporter = reporter

	var report worker.Report

	report.Control = new(int64(0))
	log := slog.New(slog.DiscardHandler)

	twice := func() {
		for range 2 {
			_, err := reporter.attempt(t.Context(), log, &report)
			if err != nil {
				t.Fatal(err)
			}
		}
	}

	twice()

	if !slices.Equal(sender.acked, []int64{0, 0}) || boot.free(t.Context()) {
		t.Fatalf("acknowledged %v without a stored stop, or free to boot", sender.acked)
	}

	folders.caused = nil

	twice()

	first, second := folders.look(0), folders.look(1)
	if !storedStop(first.Cause) || second.Cause != nil ||
		*report.Control != 2 || !boot.free(t.Context()) {
		t.Errorf("causes %+v and %+v, number %d", first.Cause, second.Cause, *report.Control)
	}
}

const loseEvent = "lose"

// Safety and liveness: over any order of answers, losses and restarts, each stop
// gets carried out, and no other machine ends.
func TestStopOrders(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		events := rapid.SliceOfN(rapid.SampledFrom(
			[]string{"stop first", "stop old", loseEvent, findEvent, restartEvent, "fail", "heal"},
		), 1, 12).Draw(run, "events")

		var failed string

		synctest.Test(t, func(t *testing.T) { failed = playStops(t, events) })

		if failed != "" {
			run.Fatal(failed)
		}
	})
}

// stopWorld is a worker with two running starts, and what happens to it.
type stopWorld struct {
	folders *disks
	sender  *stopping
	asked   bool // The server asked to stop the first start.
	broken  error
}

func (w *stopWorld) happen(event string) {
	switch event {
	case "stop first":
		w.asked = true
		w.sender.stops = append(w.sender.stops, stopOf(liveStart(1), 1))
	case "stop old":
		w.sender.stops = append(w.sender.stops, stopOf(liveStart(2), 9))
	case loseEvent, findEvent:
		w.sender.lose = event == loseEvent
	case "fail":
		w.broken = errUnreadable
	case "heal":
		w.broken = nil
	}
}

func (w *stopWorld) start(t *testing.T) func() {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	reporter := serving().reporter()
	reporter.Folders, reporter.Sender, reporter.Ends = w.folders, w.sender, w.sender
	done := make(chan struct{})

	go func() {
		defer close(done)

		reporter.Run(ctx, slog.New(slog.DiscardHandler))
	}()

	return func() { cancel(); <-done }
}

func playStops(t *testing.T, events []string) string {
	t.Helper()

	world := &stopWorld{
		folders: disksOf(liveStart(1), liveStart(2)),
		sender:  &stopping{noEnds: noEnds{}, stops: nil, lose: false, acked: nil},
		asked:   false, broken: nil,
	}
	folders := world.folders
	folders.caused = func() error { return world.broken }
	stop := world.start(t)

	for _, event := range events {
		folders.set(func() { world.happen(event) })

		if event == restartEvent {
			stop()

			stop = world.start(t)
		}

		time.Sleep(3 * time.Second)
		synctest.Wait()
	}

	folders.set(func() { world.sender.lose, world.broken = false, nil })
	time.Sleep(time.Minute)
	synctest.Wait()
	stop()

	switch {
	case folders.look(0).Held == world.asked:
		return "the start with a stop, or without one, is wrong"
	case !folders.look(1).Held:
		return "a stop of another reservation ended a machine"
	default:
		return ""
	}
}

// Safety: a stop for a start that the server doesn't know destroys no machine,
// and forbids a boot that's still due.
func TestUnknownStop(t *testing.T) {
	t.Parallel()

	due := folder(2)
	due.Unbooted, due.Gone = true, true
	folders := disksOf(liveStart(1), due)

	stops := []worker.Stop{stopOf(liveStart(1), 1), stopOf(due, 1)}
	stops[0].Unknown, stops[1].Unknown = true, true

	reporter := serving().reporter()
	reporter.Folders = folders

	err := reporter.heed(t.Context(), slog.New(slog.DiscardHandler), stops)

	if err != nil || folders.look(0).Cause != nil || folders.look(1).Cause == nil {
		t.Errorf("%v: %+v and %+v", err, folders.look(0), folders.look(1))
	}
}
