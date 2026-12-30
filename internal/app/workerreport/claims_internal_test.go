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

const theStart, findEvent, fullEvent = "start-1", "find", "full"

// world is one reserved start: the server's row, the worker's folder of it, and
// what goes wrong between them.
type claimWorld struct {
	noFolders
	noEnds

	disks *disks // Guards everything below with its lock.

	reservation   uint64
	claimed, stop bool
	hasInput      bool
	deadline      time.Time
	lose, full    bool
	claims, boots int
	stored        []time.Time // Each deadline that the folder has had.
	broken        string
}

func newClaimWorld() *claimWorld {
	made := new(claimWorld)
	made.disks, made.reservation = disksOf(), 1

	return made
}

func (w *claimWorld) Scan(ctx context.Context) worker.Folders { return w.disks.Scan(ctx) }

func (w *claimWorld) Cause(ctx context.Context, start worker.Folder, cause worker.Cause) error {
	return w.disks.Cause(ctx, start, cause)
}

func (w *claimWorld) Answered(ctx context.Context, start worker.Folder, answer string) error {
	return w.disks.Answered(ctx, start, answer)
}

func (w *claimWorld) Intend(_ context.Context, intent worker.Intent) error {
	w.locked(func() {
		if len(w.disks.starts) == 0 {
			start := folder(1)
			start.Reservation, start.Unclaimed, start.Gone = intent.Reservation, true, true
			w.disks.starts = []worker.Folder{start}
		}
	})

	return nil
}

func (w *claimWorld) Received(
	_ context.Context,
	start worker.Folder,
	answer worker.ClaimAnswer,
) error {
	var err error

	w.locked(func() {
		if w.full || len(w.disks.starts) == 0 {
			err = errUnreadable

			return
		}

		stored := &w.disks.starts[0]
		if !stored.Unclaimed || stored.Reservation != start.Reservation {
			return
		}

		stored.Unclaimed, stored.Unbooted = false, answer.Ended == nil
		w.stored = append(w.stored, answer.Receipt.Deadline)

		if answer.Ended != nil || answer.Receipt.Stopped {
			stored.Cause = &worker.Cause{
				Reason: worker.StoppedReason, At: time.Now(), Grace: time.Second,
			}
		}
	})

	return err
}

func (w *claimWorld) Preparation(context.Context, worker.Claim) (worker.Preparation, error) {
	var needs worker.Preparation

	needs.WorkloadID = "workload"

	return needs, nil
}

func (w *claimWorld) Refuse(context.Context, worker.Refusal) error { return nil }

// claimFolders is the folder side of a claimWorld, whose Input stores.
type claimFolders struct{ *claimWorld }

func (w claimFolders) Input(context.Context, worker.Folder, []byte) error {
	w.locked(func() { w.hasInput = true })

	return nil
}

// Input answers with the input, unless the answer gets lost.
func (w *claimWorld) Input(context.Context, worker.Claim) ([]byte, error) {
	var err error

	w.locked(func() {
		if w.lose {
			err = errUnreadable
		}
	})

	return []byte("input"), err
}

// Boot boots a claimed start once, as the folder's records allow.
func (w *claimWorld) Boot(context.Context, worker.Folder, func(context.Context) bool) error {
	w.locked(func() {
		if len(w.disks.starts) == 0 || len(w.stored) == 0 {
			w.broken = "a boot without a receipt on the disk"

			return
		}

		stored := &w.disks.starts[0]
		if !w.hasInput {
			w.broken = "a boot before the input"
		}

		if stored.Unbooted && stored.Cause == nil {
			stored.Unbooted = false
			w.boots++
		}
	})

	return nil
}

// Claim claims the reserved start once, and a repeat gets the same receipt. A
// lost answer comes after the claim.
func (w *claimWorld) Claim(_ context.Context, claim worker.Claim) (worker.ClaimAnswer, error) {
	var (
		answer worker.ClaimAnswer
		err    error
	)

	w.locked(func() {
		w.claims++

		if len(w.disks.starts) == 0 {
			w.broken = "a claim without an intent"
		}

		if claim.Reservation != w.reservation {
			err = worker.RefusalError{Answer: "claim-not-accepted"}

			return
		}

		if w.stop && !w.claimed {
			answer.Ended = &worker.Disposition{Outcome: worker.Stopped, Reason: ""}
		} else {
			if !w.claimed {
				w.claimed, w.deadline = true, time.Now().Add(time.Hour)
			}

			answer.Receipt.Deadline, answer.Receipt.Stopped = w.deadline, w.stop
		}

		if w.lose {
			err = errUnreadable
		}
	})

	return answer, err
}

func (w *claimWorld) Report(context.Context, worker.Report) (worker.Answer, error) {
	var (
		answer worker.Answer
		err    error
	)

	w.locked(func() {
		if !w.claimed && !w.stop {
			answer.Reserved = []worker.Offer{{StartID: theStart, Reservation: w.reservation}}
		}

		if w.claimed && w.stop {
			answer.Control = 1
			answer.Stops = []worker.Stop{stopOf(folder(1), w.reservation)}
		}

		if w.lose {
			err = errUnreadable
		}
	})

	return answer, err
}

func (w *claimWorld) locked(change func()) { w.disks.set(change) }

// run starts a worker on the world, and returns what ends it.
func (w *claimWorld) run(t *testing.T) func() {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	reporter := serving().reporter()
	reporter.Folders, reporter.Sender, reporter.Ends, reporter.Starts = claimFolders{w}, w, w, w
	reporter.Room = func(context.Context) bool { return true }
	done := make(chan struct{})

	go func() {
		defer close(done)

		reporter.Run(ctx, slog.New(slog.DiscardHandler))
	}()

	return func() { cancel(); <-done }
}

func (w *claimWorld) happen(event string) {
	switch event {
	case "stop":
		w.stop = true
	case loseEvent, findEvent:
		w.lose = event == loseEvent
	case fullEvent, "space":
		w.full = event == fullEvent
	}
}

// playClaims runs the events against a new world, and then lets every fault end.
func playClaims(t *testing.T, events []string) *claimWorld {
	t.Helper()

	made := newClaimWorld()
	stop := made.run(t)

	for _, event := range events {
		made.locked(func() { made.happen(event) })

		if event == restartEvent {
			stop()

			stop = made.run(t)
		}

		time.Sleep(7 * time.Second)
		synctest.Wait()
	}

	made.locked(func() { made.lose, made.full = false, false })
	time.Sleep(5 * time.Minute)
	synctest.Wait()
	stop()

	return made
}

// moved says whether the folder has had another deadline than the server's.
func (w *claimWorld) moved() bool {
	return slices.ContainsFunc(w.stored, func(deadline time.Time) bool {
		return !deadline.IsZero() && !deadline.Equal(w.deadline)
	})
}

// bootFault says what's wrong with the boots.
func (w *claimWorld) bootFault() string {
	switch {
	case w.boots > 1:
		return "two boots"
	case w.claimed && !w.stop && w.boots != 1:
		return "a claimed start never booted"
	default:
		return ""
	}
}

// claimFault says what's wrong once the faults have ended.
func (w *claimWorld) claimFault() string {
	switch {
	case w.moved():
		return "the deadline moved"
	case w.broken != "":
		return w.broken
	case w.claimed && (len(w.disks.starts) != 1 || w.disks.starts[0].Unclaimed):
		return "a claim of the server has no stored answer"
	case !w.claimed && !w.stop:
		return "the start was never claimed"
	default:
		return w.bootFault()
	}
}

// Safety: a boot comes only with a stored receipt and at most once, a claim only
// with a stored intent, and the deadline stays the
// same. Liveness: over any order of losses, restarts, stops and a full disk, the
// answer to each claim is stored in the end.
func TestClaimOrders(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		events := rapid.SliceOfN(rapid.SampledFrom(
			[]string{"stop", loseEvent, findEvent, restartEvent, fullEvent, "space", "pass"},
		), 1, 10).Draw(run, "events")

		var fault string

		synctest.Test(t, func(t *testing.T) { fault = playClaims(t, events).claimFault() })

		if fault != "" {
			run.Fatal(fault)
		}
	})
}

// The answer gets lost, then the worker restarts, then somebody stops the start:
// the same claim brings the stop, and nothing is due to boot.
func TestLostClaimThenStop(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		made := newClaimWorld()
		stop := made.run(t)

		made.locked(func() { made.lose = false })
		time.Sleep(time.Second)
		stop()

		made.locked(func() {
			made.disks.starts, made.claimed, made.stop = nil, false, false
			made.full = true // The claim's answer is lost to the worker.
		})

		stop = made.run(t)

		time.Sleep(30 * time.Second)
		stop()

		made.locked(func() { made.stop, made.full = true, false })

		stop = made.run(t)

		time.Sleep(2 * time.Minute)
		synctest.Wait()
		stop()

		start := made.disks.look(0)
		if !made.claimed || start.Unclaimed || start.Cause == nil || start.Waits() {
			t.Errorf("claimed %t, %+v", made.claimed, start)
		}
	})
}
