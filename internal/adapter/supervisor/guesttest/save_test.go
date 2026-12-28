// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guesttest_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/adapter/supervisor/supervisortest"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
)

type disks = []guestv1.SavedDisk // what a guest says that it saved

const workspace = guestv1.SavedDiskWorkspace

// save calls Save for a guest that is paused at first, and answers after delay. The
// caller of Save leaves after patience. Meanwhile, 20 commands wait: 16 in the guest,
// and the others at the host. It returns how long Save took, whether the guest has
// ended, the sum of the grace periods that it was asked for, and the error.
func save(
	t *testing.T, paused, delay, patience time.Duration, saved disks, failure error,
) string {
	t.Helper()

	var got string

	synctest.Test(t, func(t *testing.T) {
		var grace atomic.Int64

		machine := supervisortest.New(t)
		machine.Calls.Exec = hang
		machine.Calls.Shutdown = func(
			_ context.Context, params guestv1.ShutdownParams,
		) (guestv1.ShutdownResult, error) {
			grace.Add(int64(*params.GraceMs))

			time.Sleep(delay)

			return guestv1.ShutdownResult{Saved: saved}, failure
		}
		guest, _ := machine.Connect(t)

		for id := range 20 {
			go func() { _, _, _ = guest.Exec(t.Context(), params(fmt.Sprint("a-", id))) }()
		}

		synctest.Wait()
		machine.Pause(paused)

		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(patience, cancel)

		began := time.Now()
		err := guest.Save(ctx)
		// Closing the port takes a millisecond.
		took := time.Since(began).Truncate(time.Second / 10)
		over := isOver(guest)
		got = fmt.Sprint(took, over, grace.Load(), " ", err)

		time.Sleep(time.Hour) // until nothing sleeps anymore
	})

	return got
}

func TestSave(t *testing.T) {
	t.Parallel()

	const (
		unsaved = "0s false 500 the guest answered without a saved workspace"
		unknown = " the save isn't confirmed: "
		none    = unknown + "no answer from the guest: context "
	)

	check := func(want string, paused, delay, patience time.Duration, saved disks, failure error) {
		if got := save(t, paused, delay, patience, saved, failure); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}

	check("0s true 500 <nil>", 0, 0, time.Minute, disks{workspace}, nil)
	check("9s true 500 <nil>", 0, 9*time.Second, time.Minute, disks{"home", workspace}, nil)
	check(unsaved, 0, 0, time.Minute, disks{}, nil)
	check(unsaved, 0, 0, time.Minute, disks{"scratch"}, nil)
	check("0s false 500"+unknown+`guest error -32603 "internal": "\x1b[2Jfull"`,
		0, 0, time.Minute, disks{workspace}, errors.New("\x1b[2Jfull")) //nolint:err113 // any error
	check("10s false 0"+none+"deadline exceeded",
		time.Minute, 0, time.Minute, disks{workspace}, nil)
	check("1s false 500"+none+"canceled", 0, time.Minute, time.Second, disks{workspace}, nil)
}

// Whatever the guest answers, and whenever, Save only succeeds if the guest said
// within 10 seconds that it saved the workspace.
func TestSaveIsConfirmed(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		saved := rapid.Permutation(disks{workspace, "home", "scratch"}).Draw(run, "disks")
		saved = saved[:rapid.IntRange(0, 3).Draw(run, "count")]
		// Half a second off, so that the answer and the limit never come together.
		delay := time.Duration(rapid.IntRange(0, 12).Draw(run, "s"))*time.Second + time.Second/2
		ok := delay < supervisor.SaveLimit && slices.Contains(saved, workspace)
		start := fmt.Sprint(min(delay, supervisor.SaveLimit), ok, 500)

		got := save(t, 0, delay, time.Minute, saved, nil)
		if !strings.HasPrefix(got, start) || strings.HasSuffix(got, "<nil>") != ok {
			run.Fatalf("got %s, want %s", got, start)
		}
	})
}

// twoLines is the log of one long silence.
const twoLines = "the guest doesn't answer: the workload keeps running\nthe guest answers again\n"

// watch pauses the guest for each of pauses, in seconds, and returns the log. The time between
// two pauses is just enough for a check. The last pause is cut off after last, when
// ctx or the session ends, and Watch has to return at once.
func watch(t *testing.T, healthy, closes bool, last time.Duration, pauses ...int) string {
	t.Helper()

	var log strings.Builder

	synctest.Test(t, func(t *testing.T) {
		machine, over := supervisortest.New(t), false
		if healthy { // Any other guest answers with an error.
			//nolint:exhaustruct_v5 // no containerd
			machine.Calls.Health = supervisortest.Answer[guestv1.HealthParams](
				guestv1.HealthResult{UptimeMs: 1},
			)
		}

		guest, _ := machine.Connect(t)
		ctx, end := context.WithCancel(t.Context())

		go func() { guest.Watch(ctx, 5*time.Second, &log); over = true }()

		for _, seconds := range pauses {
			length := time.Duration(seconds) * time.Second
			machine.Pause(length)
			time.Sleep(length + length/4 + 7*time.Second)
		}

		machine.Pause(time.Minute)
		time.Sleep(last)

		if closes {
			guest.Close()
		} else {
			end()
		}

		synctest.Wait()

		if !over {
			t.Error("Watch goes on")
		}

		end()
		time.Sleep(time.Minute) // until the guest isn't paused anymore
	})

	return log.String()
}

// A check comes after 5 seconds, and waits for 2. So a pause of 8 seconds or more
// gives one line, and a second one within 7 seconds and a quarter of the pause. A
// pause of less than 2 seconds gives none. After a day, the guest answers all checks
// at once and keeps its session, with fewer checks queued by the backoff.
func TestWatch(t *testing.T) {
	t.Parallel()

	got := watch(t, true, false, 0, 60, 24*60*60)
	// The end comes during a check, and isn't the guest's silence.
	got += watch(t, true, false, 6*time.Second) + watch(t, true, true, 6*time.Second)
	if got != twoLines+twoLines {
		t.Errorf("two pauses, and none: %s", got)
	}

	rapid.Check(t, func(run *rapid.T) {
		short := rapid.SliceOfN(rapid.IntRange(0, 1), 0, 3).Draw(run, "short")
		long := rapid.SliceOfN(rapid.IntRange(8, 3600), 0, 3).Draw(run, "long")
		pauses := rapid.Permutation(slices.Concat(short, long)).Draw(run, "pauses")
		healthy, closes := rapid.Bool().Draw(run, "healthy"), rapid.Bool().Draw(run, "closes")

		got := watch(t, healthy, closes, time.Second, pauses...)
		if got != strings.Repeat(twoLines, len(long)) {
			run.Fatalf("%d long pauses: %s", len(long), got)
		}
	})
}

type clockTrace struct {
	before, jump, during   time.Duration
	delivery, apply, every time.Duration
	silent, refuse         bool
	stop                   string
	want                   int32 // live calls, beside the one at boot
}

// guestClock keeps wall time and the applied guest time as offsets from the
// virtual clock. A host wall jump changes only the host offset.
type guestClock struct {
	t     *testing.T
	trace clockTrace

	wallOffset, guestOffset          atomic.Int64
	calls, checks, lastCheck, active atomic.Int32
}

func (c *guestClock) wallTime() time.Time {
	return time.Now().Round(0).Add(time.Duration(c.wallOffset.Load()))
}

func (c *guestClock) difference() time.Duration {
	applied := time.Now().Round(0).Add(time.Duration(c.guestOffset.Load()))

	return applied.Sub(c.wallTime())
}

func (c *guestClock) health(ctx context.Context, machine *testVM) (guestv1.HealthResult, error) {
	select {
	case <-time.After(500 * time.Millisecond):
	case <-ctx.Done():
		return guestv1.HealthResult{}, context.Canceled
	}

	if c.checks.Add(1) == 1 && c.trace.delivery > 0 {
		// The health reply gets through. The following request sits unread.
		machine.Pause(c.trace.delivery)
	}

	//nolint:exhaustruct_v5 // no containerd
	return guestv1.HealthResult{UptimeMs: 1}, nil
}

var errClockBusy = errors.New("clock busy")

func (c *guestClock) apply(
	_ context.Context,
	params guestv1.SyncClockParams,
) (guestv1.SyncClockResult, error) {
	if c.active.Add(1) != 1 {
		c.t.Error("clock corrections overlapped")
	}

	defer c.active.Add(-1)

	call := c.calls.Add(1)
	if call > 1 {
		check := c.checks.Load()
		if check == 0 || c.lastCheck.Swap(check) == check {
			c.t.Error("correction without a new health answer")
		}

		if params.UnderscoreMeta != nil {
			c.t.Error("live correction requested a different time limit")
		}
	}

	if call == 2 {
		time.Sleep(c.trace.apply)

		if c.trace.refuse {
			return guestv1.SyncClockResult{}, errClockBusy
		}
	}

	stamp, err := time.Parse(time.RFC3339Nano, params.Now)
	if err == nil {
		c.guestOffset.Store(int64(stamp.Sub(time.Now().Round(0))))
	}

	return guestv1.SyncClockResult{}, err //nolint:wrapcheck // stand-in returns the parse failure
}

func (c *guestClock) shift(machine *testVM, expect func(int32)) time.Time {
	trace := c.trace
	if trace.before != 0 {
		c.wallOffset.Add(int64(trace.before))
		time.Sleep(6 * time.Second)
		expect(1)
	}

	c.wallOffset.Add(int64(trace.jump))

	wake := time.Now()

	if trace.silent {
		machine.Pause(9 * time.Second)
		time.Sleep(8 * time.Second)
		expect(1)
	}

	if trace.during != 0 || trace.stop != "" {
		time.Sleep(6 * time.Second)
		c.wallOffset.Add(int64(trace.during))

		wake = time.Now()
	}

	return wake
}

func watchClock(t *testing.T, trace clockTrace, report func(string, ...any)) {
	t.Helper()

	synctest.Test(t, func(t *testing.T) {
		machine := supervisortest.New(t)
		//nolint:exhaustruct_v5 // offsets and counts start at zero
		clock := &guestClock{t: t, trace: trace}

		machine.Config.WallClock = clock.wallTime
		machine.Calls.Health = func(ctx context.Context, _ guestv1.HealthParams) (guestv1.HealthResult, error) {
			return clock.health(ctx, machine)
		}
		machine.Calls.SyncClock = clock.apply

		guest, _ := machine.Connect(t)
		expect := func(want int32) {
			synctest.Wait()

			if got := clock.calls.Load(); got != want {
				report("got %d clock calls, want %d (including boot)", got, want)
			}
		}
		expect(1)

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		done := make(chan time.Time, 1)

		go func() {
			guest.Watch(ctx, cmp.Or(trace.every, 5*time.Second), io.Discard)

			done <- time.Now()
		}()

		wake := clock.shift(machine, expect)

		switch trace.stop {
		case "cancel":
			expect(2)
			checkWatchEnds(t, cancel, done, trace.apply)

			return
		case "close":
			expect(2)
			checkWatchEnds(t, guest.Close, done, trace.apply)

			return
		}

		time.Sleep(time.Until(wake.Add(time.Minute)))
		expect(1 + trace.want)

		if skew := clock.difference(); skew.Abs() > 2*time.Second {
			report("applied guest clock is %s off at one minute", skew)
		}

		time.Sleep(15 * time.Second)
		expect(1 + trace.want)
	})
}

func checkWatchEnds(t *testing.T, stop func(), done <-chan time.Time, delay time.Duration) {
	t.Helper()

	stopping := time.Now()

	stop()

	synctest.Wait()

	select {
	case ended := <-done:
		if !ended.Equal(stopping) {
			t.Errorf("Watch took %s to stop", ended.Sub(stopping))
		}
	default:
		t.Error("Watch remained in the clock call")
	}

	time.Sleep(delay) // let the stand-in finish its delayed application
}

//nolint:exhaustruct_v5 // each trace sets only the events it needs
func TestWatchSyncsClockAfterSleep(t *testing.T) {
	t.Parallel()

	const sleep = 10 * time.Minute

	for _, witness := range []struct {
		name  string
		trace clockTrace
	}{
		{"ordinary ticks", clockTrace{}},
		{"sleep before first check", clockTrace{jump: sleep, want: 1}},
		{"accumulated forward threshold", clockTrace{before: 999 * time.Millisecond, jump: time.Millisecond, want: 1}},
		{"backward threshold", clockTrace{jump: -time.Second, want: 1}},
		{"silence", clockTrace{jump: sleep, silent: true, want: 1}},
		{"slow application", clockTrace{jump: sleep, apply: 3 * time.Second, want: 2}},
		{"serial corrections", clockTrace{
			jump: sleep, apply: 750 * time.Millisecond, every: 100 * time.Millisecond, want: 1,
		}},
		{"reply arrives after timeout", clockTrace{jump: sleep, delivery: 3 * time.Second, want: 2}},
		{"refusal", clockTrace{jump: sleep, refuse: true, want: 2}},
		{"second sleep during correction", clockTrace{jump: sleep, during: sleep, apply: 750 * time.Millisecond, want: 2}},
		{"wall step back to boot offset", clockTrace{jump: sleep, during: -sleep, apply: 750 * time.Millisecond, want: 2}},
		{"timestamp too old on reply", clockTrace{
			jump: sleep, during: 500 * time.Millisecond, delivery: time.Second, apply: 750 * time.Millisecond, want: 2,
		}},
		{"cancel in flight", clockTrace{jump: sleep, apply: 3 * time.Second, stop: "cancel"}},
		{"close in flight", clockTrace{jump: sleep, apply: 3 * time.Second, stop: "close"}},
	} {
		t.Run(witness.name, func(t *testing.T) {
			t.Parallel()

			watchClock(t, witness.trace, t.Errorf)
		})
	}

	t.Run("generated jumps", func(t *testing.T) {
		t.Parallel()

		rapid.Check(t, func(run *rapid.T) {
			ms := rapid.OneOf(rapid.IntRange(-1100, 1100), rapid.IntRange(-86400000, 86400000)).
				Draw(run, "wall step ms")
			trace := clockTrace{jump: time.Duration(ms) * time.Millisecond}

			if trace.jump.Abs() >= time.Second {
				trace.want = 1
			}

			watchClock(t, trace, run.Errorf)
		})
	})
}

// TestWatchLogsClockRefusal checks that Watch logs one line per refusal episode
// when the guest refuses syncClock, and nothing for transient errors.
func TestWatchLogsClockRefusal(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var (
			log        strings.Builder
			wallOffset atomic.Int64
			call       atomic.Int32
		)

		machine := supervisortest.New(t)
		machine.Config.WallClock = func() time.Time {
			return time.Now().Round(0).Add(time.Duration(wallOffset.Load()))
		}
		//nolint:exhaustruct_v5 // no containerd
		machine.Calls.Health = supervisortest.Answer[guestv1.HealthParams](
			guestv1.HealthResult{UptimeMs: 1},
		)
		machine.Calls.SyncClock = func(
			context.Context, guestv1.SyncClockParams,
		) (guestv1.SyncClockResult, error) {
			switch call.Add(1) {
			case 1, 6: // boot, and recovery after first refusal episode
				return guestv1.SyncClockResult{}, nil
			case 2: // transient timeout
				return guestv1.SyncClockResult{}, &hostconn.CallError{
					Code: guestv1.ErrorCodeDeadlineExceeded, Reason: "deadline_exceeded",
					Err: errClockBusy,
				}
			case 3: // transient saturation
				return guestv1.SyncClockResult{}, &hostconn.CallError{
					Code: guestv1.ErrorCodeResourceExhausted, Reason: "too_many_calls",
					Err: errClockBusy,
				}
			case 4, 5: // first refusal episode (2 tries -> 1 log line)
				return guestv1.SyncClockResult{}, &hostconn.CallError{
					Code: guestv1.ErrorCodeInternal, Reason: "settimeofday_failed",
					Err: errClockBusy,
				}
			default: // second refusal episode (2 tries -> 1 log line)
				return guestv1.SyncClockResult{}, &hostconn.CallError{
					Code: guestv1.ErrorCodeMethodNotFound, Reason: "unknown_method",
					Err: errClockBusy,
				}
			}
		}

		guest, _ := machine.Connect(t)

		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})

		go func() { defer close(done); guest.Watch(ctx, 5*time.Second, &log) }()

		wallOffset.Add(int64(10 * time.Minute))
		time.Sleep(26 * time.Second) // calls 2..6

		wallOffset.Add(int64(10 * time.Minute))
		time.Sleep(11 * time.Second) // calls 7..8

		cancel()
		<-done

		want := "the guest refused its clock: settimeofday_failed\n" +
			"the guest refused its clock: unknown_method\n"
		if got := log.String(); got != want {
			t.Errorf("log = %q, want %q", got, want)
		}
	})
}
