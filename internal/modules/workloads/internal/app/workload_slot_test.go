// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

const oldSlot = "old"

const (
	mac = "darwin_arm64"
	// soon is how long a free slot may stay unnoticed.
	soon = 5 * time.Second
)

var (
	errUnread, errNoFolder = errors.New("unreadable lock"), errors.New("no folder")
	errNoPermit            = errors.New("a waiting poll got no permit")
	errBroken              = errors.New("the gate broke a rule")
)

// fakeSlot stands in for the locks in the state folder.
type fakeSlot struct {
	mu     sync.Mutex
	held   map[string]bool
	unread error
	err    error
	looks  int
}

func (s *fakeSlot) Held(context.Context) (workloads.Locks, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.looks++

	return workloads.Locks{Held: slices.Sorted(maps.Keys(s.held)), Unread: s.unread}, s.err
}

func (s *fakeSlot) set(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	change()
}

func (s *fakeSlot) free() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.held) == 0 && s.unread == nil && s.err == nil
}

func newSlot(held ...string) *fakeSlot {
	var slot fakeSlot

	slot.held = map[string]bool{}
	for _, name := range held {
		slot.held[name] = true
	}

	return &slot
}

// A platform whose workers take no launches is refused before the gate looks at a lock.
func TestGatePlatform(t *testing.T) {
	t.Parallel()

	for platform, want := range map[string]struct {
		err   error
		looks int
	}{
		mac:             {nil, 1},
		"linux_amd64":   {workloads.ErrWorkerNoLaunches, 0},
		"windows_amd64": {workloads.ErrWorkerPlatform, 0},
	} {
		slot := newSlot(oldSlot)

		err := app.NewGate(slot, newSlot(), platform, slog.New(slog.DiscardHandler)).
			Open(t.Context())
		if !errors.Is(err, want.err) || slot.looks != want.looks {
			t.Errorf("%s: got %v after %d looks, want %v after %d",
				platform, err, slot.looks, want.err, want.looks)
		}
	}

	slot := newSlot()
	slot.err = errNoFolder

	err := app.NewGate(slot, newSlot(), mac, slog.New(slog.DiscardHandler)).Open(t.Context())
	if !errors.Is(err, errNoFolder) {
		t.Errorf("without a folder: %v", err)
	}
}

// Liveness: a lock that's held for hours ends nothing, and the permit comes within seconds
// after the lock is free.
func TestGateLongHold(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		slot := newSlot(oldSlot)
		gate := app.NewGate(slot, newSlot(), mac, slog.New(slog.DiscardHandler))
		granted := make(chan error, 1)

		go func() { granted <- gate.Acquire(t.Context()) }()

		time.Sleep(3 * time.Hour)

		if len(granted) != 0 || !gate.Busy(t.Context()) {
			t.Fatalf("after three hours: %d permits, busy %t", len(granted), gate.Busy(t.Context()))
		}

		slot.set(func() { delete(slot.held, oldSlot) })

		freed := time.Now()

		err := <-granted
		if err != nil || time.Since(freed) > soon || gate.Busy(t.Context()) {
			t.Fatalf("%v after %s, busy %t", err, time.Since(freed), gate.Busy(t.Context()))
		}

		gate.Release()
	})
}

// Liveness: the end of the context ends a wait at once, and leaves the permit free.
func TestGateStop(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		slot := newSlot(oldSlot)
		gate := app.NewGate(slot, newSlot(), mac, slog.New(slog.DiscardHandler))
		ctx, cancel := context.WithCancel(t.Context())
		ended := make(chan error, 2)

		go func() { ended <- gate.Wait(ctx) }()
		go func() { ended <- gate.Acquire(ctx) }()

		synctest.Wait()

		stopped := time.Now()

		cancel()

		for range 2 {
			err := <-ended
			if !errors.Is(err, context.Canceled) || time.Since(stopped) != 0 {
				t.Fatalf("%v after %s", err, time.Since(stopped))
			}
		}

		err := gate.Acquire(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("after the end: %v", err)
		}

		slot.set(func() { clear(slot.held) })

		err = gate.Acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}
	})
}

// The log has one line for each change of the locks, with the workload or the error.
func TestGateLog(t *testing.T) {
	t.Parallel()

	var text bytes.Buffer

	slot := newSlot()
	gate := app.NewGate(slot, newSlot(), mac, slog.New(slog.NewTextHandler(&text, nil)))

	for _, change := range []func(){
		func() {},
		func() { slot.held["first"] = true },
		func() {},
		func() { slot.unread = errUnread },
		func() { slot.unread = nil; clear(slot.held) },
		func() {},
	} {
		slot.set(change)
		gate.Busy(t.Context())
	}

	lines := strings.Split(strings.TrimSpace(text.String()), "\n")
	for i, want := range []string{
		`level=INFO msg="worker slot check" workload=first`,
		`level=WARN msg="worker slot check" workload=first error="unreadable lock"`,
		`level=INFO msg="worker slot free"`,
	} {
		if len(lines) != 3 || !strings.HasSuffix(lines[i], want) {
			t.Fatalf("logged %q", lines)
		}
	}
}

// gateRun is one order of polls, launches, ends and locks against a gate.
type gateRun struct {
	slot    *fakeSlot
	gate    *app.Gate
	granted chan bool // Each permit, with whether the locks were free when it came.
	waiting int
	out     bool
	running bool
}

// gateEvent is one thing that happens to a gate, or to the locks of its slot.
type gateEvent struct{ what, lock string }

func (r *gateRun) poll(ctx context.Context) {
	if r.waiting == 2 {
		return
	}

	r.waiting++

	go func() {
		if r.gate.Acquire(ctx) == nil {
			r.granted <- r.slot.free()
		}
	}()
}

func (r *gateRun) release() {
	if r.out {
		r.gate.Release()
		r.out, r.running = false, false
	}
}

func (r *gateRun) step(ctx context.Context, event gateEvent) {
	switch event.what {
	case "hold":
		r.slot.set(func() { r.slot.held[event.lock] = true })
	case "free":
		r.slot.set(func() { delete(r.slot.held, event.lock) })
	case "break":
		r.slot.set(func() { r.slot.unread = errUnread })
	case "mend":
		r.slot.set(func() { r.slot.unread = nil })
	case "poll":
		r.poll(ctx)
	case "launch":
		if r.out {
			r.gate.Run()
			r.running = true
		}
	case endStep:
		r.release()
	default:
		time.Sleep(soon)
	}
}

// check is the safety of one moment: at most one permit, none while a lock was held, and
// busy exactly while a launch runs or a lock is held.
func (r *gateRun) check(ctx context.Context) error {
	synctest.Wait()

	for len(r.granted) > 0 {
		if free := <-r.granted; r.out || !free {
			return fmt.Errorf("%w: a permit while one was out: %t, with free locks: %t",
				errBroken, r.out, free)
		}

		r.out = true
		r.waiting--
	}

	if busy := r.gate.Busy(ctx); busy != (r.running || !r.slot.free()) {
		return fmt.Errorf("%w: busy %t with a launch: %t, and free locks: %t",
			errBroken, busy, r.running, r.slot.free())
	}

	return nil
}

// play runs the events, and then ends the last launch and frees every lock.
func (r *gateRun) play(ctx context.Context, events []gateEvent) error {
	for _, event := range events {
		r.step(ctx, event)

		err := r.check(ctx)
		if err != nil {
			return fmt.Errorf("after %+v: %w", event, err)
		}
	}

	r.release()
	r.slot.set(func() { clear(r.slot.held); r.slot.unread = nil })

	err := r.check(ctx)
	if err != nil {
		return err
	}

	waiting := r.waiting

	time.Sleep(soon)

	err = r.check(ctx)
	if err == nil && waiting > 0 && !r.out {
		err = errNoPermit
	}

	return err
}

// Safety: over any order of polls, launches, ends and held locks, there are never two
// permits, and the worker never counts as ready while a lock is held or a launch runs.
// Liveness: it's ready again once the last one has ended, and a waiting poll then gets
// its permit.
func TestGateOrders(t *testing.T) {
	t.Parallel()

	event := rapid.Custom(func(draw *rapid.T) gateEvent {
		return gateEvent{
			what: rapid.SampledFrom([]string{
				"hold", "free", "break", "mend", "poll", "launch", endStep, "pass",
			}).Draw(draw, "what"),
			lock: rapid.SampledFrom([]string{oldSlot, "own"}).Draw(draw, "lock"),
		}
	})

	rapid.Check(t, func(draw *rapid.T) {
		events := rapid.SliceOfN(event, 1, 30).Draw(draw, "events")

		var failed error

		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			slot := newSlot()
			run := gateRun{
				slot: slot, gate: app.NewGate(slot, newSlot(), mac, slog.New(slog.DiscardHandler)),
				granted: make(chan bool, 2), waiting: 0, out: false, running: false,
			}
			failed = run.play(ctx, events)
		})

		if failed != nil {
			draw.Fatal(failed)
		}
	})
}

// Safety: the slot is taken while any kind of workload holds it or can't be
// looked at.
func TestSlots(t *testing.T) {
	t.Parallel()

	free, held, unread, broken := newSlot(), newSlot("one"), newSlot(), newSlot()
	unread.unread, broken.err = errUnread, errNoFolder

	for name, test := range map[string]struct {
		slots  app.Slots
		held   int
		unread error
		err    error
	}{
		"nothing": {app.Slots{free, newSlot()}, 0, nil, nil},
		"held":    {app.Slots{free, held}, 1, nil, nil},
		"unread":  {app.Slots{unread, held}, 1, errUnread, nil},
		"no look": {app.Slots{held, broken}, 1, nil, errNoFolder},
	} {
		locks, err := test.slots.Held(t.Context())
		if len(locks.Held) != test.held || !errors.Is(locks.Unread, test.unread) ||
			!errors.Is(err, test.err) {
			t.Errorf("%s: %+v, %v", name, locks, err)
		}
	}
}

// scanned is a disk with these instances.
type scanned struct {
	app.Folders

	found workloads.Folders
}

func (s scanned) Scan(context.Context) workloads.Folders { return s.found }

// Safety: the server's last word alone doesn't free the slot while the virtual
// machine may still exist.
func TestFolderSlotAnswered(t *testing.T) {
	t.Parallel()

	var instance workloads.Folder

	instance.WorkloadID, instance.Answer = "one", "ended"

	var disk scanned

	disk.found.Instances = []workloads.Folder{instance}

	locks, err := app.FolderSlot{Folders: disk}.Held(t.Context())
	if err != nil || !slices.Equal(locks.Held, []string{"one"}) {
		t.Errorf("held %+v, %v", locks, err)
	}
}
