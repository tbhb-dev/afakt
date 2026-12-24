// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guesttest_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
)

// disks is what a guest says that it saved.
type disks = []guestv1.SavedDisk

// save calls Save for a guest that answers after delay. It returns how long Save
// took, whether the guest has ended, how many requests of shutdown it got, and the
// error.
func save(
	t *testing.T, delay time.Duration, saved disks, failure error,
	before func(*testVM, *supervisor.Guest),
) string {
	t.Helper()

	var got string

	synctest.Test(t, func(t *testing.T) {
		machine, requests := newMachine(t), 0
		machine.calls.Exec = hang
		machine.calls.Shutdown = func(
			ctx context.Context, params guestv1.ShutdownParams,
		) (guestv1.ShutdownResult, error) {
			if *params.GraceMs == 500 {
				requests++
			}

			select {
			case <-ctx.Done():
			case <-time.After(delay):
			}

			return guestv1.ShutdownResult{Saved: saved}, failure
		}
		guest, _ := machine.connect(t)

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		machine.cancel = cancel
		before(machine, guest)

		began := time.Now()
		err := guest.Save(ctx)
		// Closing the port takes a millisecond.
		took := time.Since(began).Truncate(time.Second / 10)
		over := isOver(guest)

		if over && !errors.Is(guest.Err(), guestconn.ErrStopped) && err == nil {
			t.Error("ended by itself:", guest.Err())
		}

		got = fmt.Sprintln(took, over, requests, err)

		time.Sleep(time.Minute) // until no guest is paused anymore
	})

	return got
}

func nothing(*testVM, *supervisor.Guest) {}

func stop(machine *testVM, _ *supervisor.Guest) { machine.cancel() }

func pause(machine *testVM, _ *supervisor.Guest) {
	machine.until.Store(new(time.Now().Add(time.Minute)))
}

// crowd starts 20 commands. Sixteen wait in the guest, and the others at the host.
func crowd(_ *testVM, guest *supervisor.Guest) {
	for i := range 20 {
		go func() { _, _, _ = guest.Exec(context.Background(), params(fmt.Sprint("a-", i))) }()
	}

	synctest.Wait()
}

func TestSave(t *testing.T) {
	t.Parallel()

	const (
		unknown = "the save isn't confirmed: "
		unsaved = "0s false 1 the guest answered without a saved workspace"
	)

	workspace := disks{guestv1.SavedDiskWorkspace}

	for name, test := range map[string]struct {
		delay   time.Duration
		saved   disks
		failure error
		before  func(*testVM, *supervisor.Guest)
		want    string
	}{
		"saved":         {0, workspace, nil, nothing, "0s true 1 <nil>"},
		"slow":          {9 * time.Second, append(disks{"home"}, workspace...), nil, nothing, "9s true 1 <nil>"},
		"nothing saved": {0, disks{}, nil, nothing, unsaved},
		"another disk":  {0, disks{"scratch"}, nil, nothing, unsaved},
		"error": {
			0, workspace, errors.New("\x1b[2Jfull"), nothing, //nolint:err113 // any error
			"0s false 1 " + unknown + `guest error -32603 "internal": "\x1b[2Jfull"`,
		},
		"silent": {
			0, workspace, nil, pause,
			"10s false 0 " + unknown + "no answer from the guest: context deadline exceeded",
		},
		"canceled": {
			5 * time.Second, workspace, nil,
			func(machine *testVM, _ *supervisor.Guest) { time.AfterFunc(time.Second, machine.cancel) },
			"1s false 1 " + unknown + "no answer from the guest: context canceled",
		},
		"lost session": {
			5 * time.Second, workspace, nil,
			func(_ *testVM, guest *supervisor.Guest) { time.AfterFunc(time.Second, guest.Close) },
			"1s true 1 " + unknown + "no answer from the guest: guest session ended",
		},
		"waiting commands": {0, workspace, nil, crowd, "0s true 1 <nil>"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := save(t, test.delay, test.saved, test.failure, test.before)
			if got != test.want+"\n" {
				t.Errorf("got %s, want %s", got, test.want)
			}
		})
	}
}

// Whatever the guest answers, and whenever, Save only succeeds if the guest said
// within 10 seconds that it saved the workspace.
func TestSaveIsConfirmed(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		all := disks{guestv1.SavedDiskWorkspace, "home", "scratch"}
		saved := rapid.Permutation(all).Draw(run, "disks")
		saved = saved[:rapid.IntRange(0, 3).Draw(run, "count")]
		// Half a second off, so that the answer and the limit never come together.
		delay := time.Duration(rapid.IntRange(0, 12).Draw(run, "s"))*time.Second + time.Second/2

		want := delay < supervisor.SaveLimit && slices.Contains(saved, guestv1.SavedDiskWorkspace)
		start := fmt.Sprint(min(delay, supervisor.SaveLimit), want, 1)

		got := save(t, delay, saved, nil, nothing)
		if !strings.HasPrefix(got, start) || strings.HasSuffix(got, "<nil>\n") != want {
			run.Fatalf("got %s, want %s", got, start)
		}
	})
}

const (
	silence = "the guest doesn't answer: the workload keeps running\n"
	again   = "the guest answers again\n"
	every   = 5 * time.Second
)

func healthy(context.Context, guestv1.HealthParams) (guestv1.HealthResult, error) {
	return guestv1.HealthResult{UptimeMs: 1, ContainerdReady: nil}, nil
}

// watch pauses the guest for each of pauses, and returns the log. The time between
// two pauses is just enough for a check. After last, end has to end Watch at once.
func watch(
	t *testing.T, broken bool, pauses []time.Duration,
	last time.Duration, end func(*testVM, *supervisor.Guest),
) string {
	t.Helper()

	var log strings.Builder

	synctest.Test(t, func(t *testing.T) {
		machine := newMachine(t)
		if !broken { // A broken guest answers each check with an error.
			machine.calls.Health = healthy
		}

		guest, _ := machine.connect(t)

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		machine.cancel = cancel
		done := make(chan struct{})

		go func() { guest.Watch(ctx, every, &log); close(done) }()

		for _, pause := range pauses {
			machine.until.Store(new(time.Now().Add(pause)))
			time.Sleep(pause + pause/4 + 7*time.Second)
		}

		time.Sleep(last)
		end(machine, guest)
		synctest.Wait()

		select {
		case <-done:
		default:
			t.Error("Watch goes on")
		}

		time.Sleep(time.Minute) // until no guest is paused anymore
	})

	return log.String()
}

// A check comes after 5 seconds, and waits for 2. So a pause of 8 seconds or more
// gives one line, and a second one within 7 seconds and a quarter of the pause. A
// pause of less than 2 seconds gives none.
func TestWatch(t *testing.T) {
	t.Parallel()

	got := watch(t, false, []time.Duration{time.Minute, time.Hour}, 0, stop)
	if want := silence + again + silence + again; got != want {
		t.Errorf("two pauses: %s", got)
	}

	rapid.Check(t, func(run *rapid.T) {
		short, long := rapid.Int64Range(0, 1900), rapid.Int64Range(8000, 3_600_000)
		pauses := rapid.SliceOfN(rapid.Map(rapid.OneOf(short, long), func(ms int64) time.Duration {
			return time.Duration(ms) * time.Millisecond
		}), 0, 5).Draw(run, "pauses")
		want := ""

		for _, pause := range pauses {
			if pause > every {
				want += silence + again //nolint:perfsprint // at most 5 times
			}
		}

		got := watch(t, rapid.Bool().Draw(run, "broken"), pauses, 0, stop)
		if got != want {
			run.Fatalf("got %s, want %s", got, want)
		}
	})
}

// The end of ctx or of the session ends Watch at once, between two checks and
// during one, and isn't the guest's silence.
func TestWatchEnds(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(*testVM, *supervisor.Guest){
		"ctx": stop, "session": func(_ *testVM, guest *supervisor.Guest) { guest.Close() },
	} {
		for _, last := range []time.Duration{time.Second, 6 * time.Second} {
			asleep := func(machine *testVM, guest *supervisor.Guest) {
				pause(machine, guest)
				time.Sleep(last)
				end(machine, guest)
			}

			got := watch(t, false, nil, 0, asleep)
			if got != "" {
				t.Errorf("%s after %v: %s", name, last, got)
			}
		}
	}
}

// mute is the guest's end of a connection that sends what's in its queue later.
type mute struct {
	net.Conn

	queue chan []byte
}

func (m mute) Write(data []byte) (int, error) {
	m.queue <- bytes.Clone(data)

	return len(data), nil
}

// send empties the queue, but not before until.
func (m mute) send(ctx context.Context, until *atomic.Pointer[time.Time]) {
	for {
		select {
		case <-ctx.Done():
			return
		case data := <-m.queue:
			time.Sleep(time.Until(*until.Load()))

			_, _ = m.Conn.Write(data)
		}
	}
}

// A guest that comes back after a day answers all checks at once. The host drops
// late answers, but more than 200 of them would end the session.
func TestLongSilence(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var (
			log   strings.Builder
			until atomic.Pointer[time.Time]
		)

		until.Store(new(time.Time))

		machine := newMachine(t)
		machine.calls.Health = healthy
		client := machine.client(func(ctx context.Context) (net.Conn, error) {
			near, err := machine.dial(ctx)
			conn := mute{near, make(chan []byte, 100_000)}

			go conn.send(t.Context(), &until) //nolint:contextcheck // it outlives the dial

			return conn, err
		})

		go func() {
			session, err := hostconn.Connect(t.Context(), client)
			if err == nil {
				_ = session.Serve(t.Context(), machine.calls)
			}
		}()

		guest, err := supervisor.Start(t.Context(), machine, machine.config)
		if err != nil {
			panic(err)
		}

		defer guest.Close()

		go guest.Watch(t.Context(), every, &log)

		const day = 24 * time.Hour

		until.Store(new(time.Now().Add(day)))
		time.Sleep(day + day/4 + 7*time.Second)

		if isOver(guest) || log.String() != silence+again {
			t.Errorf("ended: %v, log: %s", guest.Err(), log.String())
		}
	})
}
