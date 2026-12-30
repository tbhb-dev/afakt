// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerreport

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// workerOn starts a worker on these folders, and returns what ends it.
func workerOn(t *testing.T, folders Folders) func() {
	t.Helper()

	sender := &stopping{noEnds: noEnds{}, stops: nil, lose: false, acked: nil}
	reporter := serving().reporter()
	reporter.Folders, reporter.Sender, reporter.Ends = folders, sender, sender
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		defer close(done)

		reporter.Run(ctx, slog.New(slog.DiscardHandler))
	}()

	return func() { cancel(); <-done }
}

const limit, later = time.Minute, time.Hour

// limited is a start with limits, and how the worker finds it.
type limited struct {
	deadline, expires time.Duration
	booting, off      bool
	want              string
}

func (l limited) start() worker.Folder {
	start := liveStart(1)
	start.Marker = !l.booting

	if l.deadline > 0 {
		start.Deadline = time.Now().Add(l.deadline)
	}

	if l.expires > 0 {
		start.ExpiresAt = time.Now().Add(l.expires)
	}

	if l.off {
		start.Held, start.Unbooted = false, true
	}

	return start
}

// play runs a worker past the limit, and says what's wrong.
func (l limited) play(t *testing.T) string {
	t.Helper()

	folders := disksOf(l.start())

	if l.off {
		time.Sleep(2 * limit)
	}

	stop := workerOn(t, folders)

	defer stop()

	if !l.off {
		time.Sleep(limit - time.Second)
		synctest.Wait()

		if got := folders.look(0); got.Cause != nil || !got.Held {
			return "stopped early"
		}
	}

	time.Sleep(3 * time.Second)
	synctest.Wait()

	got := folders.look(0)
	reason := ""

	if got.Cause != nil {
		reason = got.Cause.Reason
	}

	if reason != l.want || got.Held && l.want != "" {
		return "ended with the reason " + reason
	}

	return ""
}

// inputs is a server with one answer about each input.
type inputs struct {
	Starts

	data []byte
	err  error
}

func (i inputs) Input(context.Context, worker.Claim) ([]byte, error) { return i.data, i.err }

// Safety: nothing boots without the whole input, an input that the server no
// longer has ends the start, and the file goes only once the machine is gone.
func TestInputBeforeBoot(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		err    error
		ready  bool
		reason string
	}{
		"there": {nil, true, ""},
		"cut":   {errUnreadable, false, ""},
		"gone":  {worker.RefusalError{Answer: "input-damaged"}, false, worker.InputReason},
	} {
		synctest.Test(t, func(t *testing.T) {
			folders := disksOf(folder(1))

			var run delivery

			run.log, run.Folders = slog.New(slog.DiscardHandler), folders
			run.Starts = inputs{Starts: nil, data: []byte("x"), err: test.err}

			var sender worker.Claim

			ready, err := run.input(t.Context(), sender, folders.look(0))
			reason := ""

			if cause := folders.look(0).Cause; cause != nil {
				reason = cause.Reason
			}

			if ready != test.ready || reason != test.reason || (err != nil) != (name == "cut") {
				t.Errorf("%s: ready %t, %q, %v", name, ready, reason, err)
			}
		})
	}
}

// Safety: a start isn't stopped before a limit of its receipt. Liveness: within
// two seconds after it, the start has the limit's reason and gets stopped, also
// during a boot and after a time in which the worker was off.
func TestLimits(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]limited{
		"the deadline":         {limit, later, false, false, worker.DeadlineReason},
		"the time to live":     {later, limit, false, false, worker.ExpiredReason},
		"during the boot":      {limit, 0, true, false, worker.DeadlineReason},
		"the worker was off":   {limit, 0, false, true, worker.DeadlineReason},
		"a start without them": {0, 0, false, false, ""},
	} {
		synctest.Test(t, func(t *testing.T) {
			fault := test.play(t)
			if fault != "" {
				t.Errorf("%s: %s", name, fault)
			}
		})
	}
}

// booting counts the boots of its folders.
type booting struct {
	noFolders

	boots *atomic.Int32
}

func (b booting) Boot(context.Context, worker.Folder, func(context.Context) bool) error {
	b.boots.Add(1)

	return nil
}

// Safety: a start that's due, with its input there, doesn't boot before the
// server has taken a report of this run.
func TestNoBootWithoutAnswer(t *testing.T) {
	t.Parallel()

	var (
		boots    atomic.Int32
		run      delivery
		accepted worker.Claim
	)

	start := folder(1)
	start.Unbooted, start.HasInput, start.Gone = true, true, true
	run.log, run.Folders = slog.New(slog.DiscardHandler), booting{noFolders{}, &boots}
	run.Room = openRoom{}

	run.boot(t.Context(), nil, start)
	run.work.wait()

	if boots.Load() != 0 {
		t.Fatal("booted without an answer")
	}

	run.boot(t.Context(), &accepted, start)
	run.work.wait()

	if boots.Load() != 1 {
		t.Errorf("%d boots", boots.Load())
	}
}

// openRoom is a slot that no launch wants.
type openRoom struct{}

func (openRoom) Free(context.Context) bool { return true }

func (openRoom) Reserve(record func() error) (bool, error) { return true, record() }

// launchRoom is one that a launch takes between the preparation and the intent.
type launchRoom struct{}

func (launchRoom) Free(context.Context) bool { return true }

func (launchRoom) Reserve(func() error) (bool, error) { return false, nil }

// Safety: a launch that has the slot by then keeps the intent off the disk.
func TestNoIntentBesideLaunch(t *testing.T) {
	t.Parallel()

	for room, intents := range map[Room]int{openRoom{}: 1, launchRoom{}: 0} {
		world := newClaimWorld()
		run := new(delivery)
		run.log, run.Folders = slog.New(slog.DiscardHandler), claimFolders{world}
		run.Starts, run.Room, run.taken = world, room, new(taken)

		var claim worker.Claim

		claim.StartID, claim.Reservation = theStart, 1
		run.taken.offer([]worker.Offer{{StartID: theStart, Reservation: 1}})

		err := run.prepare(t.Context(), claim)
		if found := world.disks.Scan(t.Context()); err != nil || len(found.Starts) != intents {
			t.Errorf("%T: %d intents, %v", room, len(found.Starts), err)
		}
	}
}
