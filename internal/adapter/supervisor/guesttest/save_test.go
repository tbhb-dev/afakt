// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guesttest_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
)

type disks = []guestv1.SavedDisk // what a guest says that it saved

const workspace = guestv1.SavedDiskWorkspace

func (m *testVM) pause(length time.Duration) { m.until.Store(new(time.Now().Add(length))) }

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
		machine, grace := newMachine(t), 0
		machine.calls.Exec = hang
		machine.calls.Shutdown = func(
			_ context.Context, params guestv1.ShutdownParams,
		) (guestv1.ShutdownResult, error) {
			grace += *params.GraceMs

			time.Sleep(delay)

			return guestv1.ShutdownResult{Saved: saved}, failure
		}
		guest, _ := machine.connect(t)

		for id := range 20 {
			go func() { _, _, _ = guest.Exec(t.Context(), params(fmt.Sprint("a-", id))) }()
		}

		synctest.Wait()
		machine.pause(paused)

		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(patience, cancel)

		began := time.Now()
		err := guest.Save(ctx)
		// Closing the port takes a millisecond.
		took := time.Since(began).Truncate(time.Second / 10)
		over := isOver(guest)
		got = fmt.Sprint(took, over, grace, " ", err)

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
		machine, over := newMachine(t), false
		if healthy { // Any other guest answers with an error.
			//nolint:exhaustruct_v5 // no containerd
			machine.calls.Health = answer[guestv1.HealthParams](guestv1.HealthResult{UptimeMs: 1})
		}

		guest, _ := machine.connect(t)
		ctx, end := context.WithCancel(t.Context())

		go func() { guest.Watch(ctx, 5*time.Second, &log); over = true }()

		for _, seconds := range pauses {
			length := time.Duration(seconds) * time.Second
			machine.pause(length)
			time.Sleep(length + length/4 + 7*time.Second)
		}

		machine.pause(time.Minute)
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
// at once. The host drops late answers, but more than 200 would end the session.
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
