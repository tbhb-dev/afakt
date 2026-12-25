// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package update_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/update"
)

// succeeded is what a run at now remembers, when nothing went wrong.
func succeeded(now time.Time) update.Record {
	var record update.Record

	record.LastRun = now

	return record
}

// model is which release waits, after how many failures, and until when.
type model struct {
	release  string
	failures int
	until    time.Time
}

func (m model) waits(h *host) bool {
	return m.release == h.listed && m.until.After(h.now) && m.until.Sub(h.now) <= time.Hour
}

func (m model) failed(h *host) model {
	waits := []time.Duration{10 * time.Minute, 20 * time.Minute, 40 * time.Minute, time.Hour}
	if m.release != h.listed {
		m.failures = 0
	}

	return model{h.listed, m.failures + 1, h.now.Add(waits[min(m.failures, len(waits)-1)])}
}

// Whatever releases come, runs fail, get interrupted or killed, and however the
// clock jumps: a release that failed isn't tried again before its time, no other
// one waits, no wait is longer than an hour, no link moves back, and only a missing
// version is downloaded. With a run every 5 minutes that nothing stops, the work is
// done within an hour.
func TestUpdateRuns(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		host := newHost(
			rapid.SampledFrom([]string{"v1", newest, "v3"}).Draw(run, current),
			rapid.SampledFrom([]string{"", "v1", newest, "v3"}).Draw(run, updater))

		var want model

		for range rapid.IntRange(1, 12).Draw(run, "runs") {
			host.now = host.now.Add(rapid.SampledFrom([]time.Duration{
				0, time.Second, 10 * time.Minute, time.Hour, -2 * time.Hour, -time.Minute,
			}).Draw(run, "clock"))

			if host.listed < "v9" && rapid.Bool().Draw(run, "publish") {
				host.listed, host.installed = "v"+string(host.listed[1]+1), false
			}

			host.failAt = rapid.SampledFrom([]string{
				"", list, verify, "download", useCurrent, useUpdater,
			}).Draw(run, "step")
			want = step(run, host, want, rapid.SampledFrom([]string{
				"fail", "interrupt", "kill", "install",
			}).Draw(run, "how"))
		}

		host.failAt = ""

		_, err := on(host).Update(run.Context())
		for range time.Hour / (5 * time.Minute) {
			if err != nil {
				host.now = host.now.Add(5 * time.Minute)
				_, err = on(host).Update(run.Context())
			}
		}

		if err != nil || host.current < host.listed || host.updater < host.listed ||
			host.saved != succeeded(host.now) {
			run.Fatalf("after an hour: %v, %+v", err, host)
		}
	})
}

// step makes one run, checks what holds for it, and returns what waits afterwards.
func step(run *rapid.T, host *host, want model, how string) model {
	ctx, cancel := context.WithCancel(run.Context())
	defer cancel()

	host.stop = map[string]func(){
		"interrupt": cancel, "kill": func() { panic(how) },
	}[how]
	if host.stop == nil {
		host.stop = func() {}
	}

	before := *host
	host.calls = nil
	moves := host.listed > host.current || host.listed > host.updater
	waiting := moves && want.waits(host)

	var err error

	func() {
		defer func() { _ = recover() }() // The record stays as the killed run left it.

		if how == "install" {
			_, err = on(host).Install(ctx)
		} else {
			_, err = on(host).Update(ctx)
		}
	}()

	hit := slices.Contains(host.calls, host.failAt)
	if host.current < before.current || host.updater < before.updater || host.busy ||
		len(host.wrong) > 0 {
		run.Fatalf("from %+v to %+v", before, host)
	}

	switch {
	case how == "install":
		if hit || err != nil {
			if host.saved != before.saved {
				run.Fatalf("a failed install saved %+v, %v", host.saved, err)
			}

			return want
		}

		var forgiven update.Record
		if before.saved.Error == "" {
			forgiven = before.saved
		}

		if host.saved != forgiven {
			run.Fatalf("an install saved %+v", host.saved)
		}

		return model{}
	case hit && how == "interrupt":
		if host.saved != before.saved {
			run.Fatalf("an interrupted run saved %+v", host.saved)
		}

		return want
	case hit && host.failAt == list:
		if how == "fail" && !want.waits(host) {
			want.until = time.Time{}
		}

		return want
	case waiting:
		if !errors.Is(err, update.ErrWaiting) || host.saved != before.saved ||
			slices.Contains(host.calls, clean) {
			run.Fatalf("too early: %v, calls %q", err, host.calls)
		}

		return want
	case slices.Contains(host.calls, clean) != moves || before.Has(host.listed) &&
		slices.Contains(host.calls, "download"):
		run.Fatalf("%v: calls %q from %+v", err, host.calls, before)
	}

	if !hit {
		if err != nil || host.saved != succeeded(host.now) {
			run.Fatalf("nothing failed: %v, saved %+v", err, host.saved)
		}

		return model{}
	}

	want = want.failed(host)
	if got := host.saved; got.Release != want.release || got.Failures != want.failures ||
		!got.RetryAt.Equal(want.until) || got.Error == "" {
		run.Fatalf("saved %+v, want %+v", got, want)
	}

	return want
}

func TestUpdateWaitsLongerEachTime(t *testing.T) {
	t.Parallel()

	host := newHost("v1", "v1")
	host.failAt = "download"

	for _, minutes := range []int{10, 20, 40, 60, 60} {
		_, err := on(host).Update(t.Context())
		if !errors.Is(err, errFake) {
			t.Fatalf("a failed download: %v", err)
		}

		host.now = host.now.Add(time.Duration(minutes)*time.Minute - time.Second)
		host.calls = nil

		// Only the list says whether there's a newer one.
		_, err = on(host).Update(t.Context())
		if !errors.Is(err, update.ErrWaiting) || slices.Contains(host.calls, verify) {
			t.Fatalf("a second before %d minutes: %v, %q", minutes, err, host.calls)
		}

		host.now = host.now.Add(time.Second)
	}
}

// Only the release that failed waits.
func TestNewerReleaseDoesNotWait(t *testing.T) {
	t.Parallel()

	host := newHost("v1", "v1")
	host.saved = update.Record{
		LastRun: host.now, Error: "broken", Release: newest, Failures: 7,
		RetryAt: host.now.Add(time.Hour),
	}
	host.listed, host.failAt = "v3", useUpdater

	_, err := on(host).Update(t.Context())
	if !errors.Is(err, errFake) || host.saved.Release != "v3" || host.saved.Failures != 1 ||
		!host.saved.RetryAt.Equal(host.now.Add(10*time.Minute)) {
		t.Errorf("a broken one: %v, saved %+v", err, host.saved)
	}

	host.listed, host.failAt, host.installed = "v4", "", false

	version, err := on(host).Update(t.Context())
	if err != nil || version != "v4" || host.saved != succeeded(host.now) {
		t.Errorf("a good one: %q, %v, saved %+v", version, err, host.saved)
	}
}

// An install doesn't wait. It ends the wait, and doesn't claim that an update ran.
func TestInstallEndsTheWait(t *testing.T) {
	t.Parallel()

	host := newHost("v1", "v1")
	host.failAt = "download"
	_, _ = on(host).Update(t.Context())
	host.failAt = ""

	version, err := on(host).Install(t.Context())
	if err != nil || version != newest || host.saved != succeeded(time.Time{}) {
		t.Errorf("after the failures: %q, %v, saved %+v", version, err, host.saved)
	}

	before := succeeded(host.now)
	host.saved, host.now = before, host.now.Add(time.Hour)

	_, err = on(host).Install(t.Context())
	if err != nil || host.saved != before {
		t.Errorf("a repair: %v, saved %+v", err, host.saved)
	}
}

func TestUpdateRemembers(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		failAt  string
		stop    bool
		waiting bool // An earlier try of the release failed.
		want    error
		message string
		wait    bool // Now it waits.
	}{
		"no network":             {list, false, false, errFake, "fake", false},
		"no network in a wait":   {list, false, true, errFake, "broken", true},
		"interrupted at first":   {list, true, false, errFake, "", false},
		"interrupted in a trial": {useUpdater, true, false, context.Canceled, "", false},
		"a broken afaktup":       {useUpdater, false, false, errFake, "update to v2: fake", true},
	} {
		ctx, cancel := context.WithCancel(t.Context())
		host := newHost("v1", "v1")
		host.failAt = test.failAt

		if test.stop {
			host.stop = cancel
		}

		if test.waiting {
			host.saved.Error, host.saved.Release = "broken", newest
			host.saved.RetryAt = host.now.Add(time.Minute)
		}

		_, err := on(host).Update(ctx)
		if !errors.Is(err, test.want) || host.saved.Error != test.message ||
			host.saved.RetryAt.IsZero() == test.wait {
			t.Errorf("%s: %v, saved %+v", name, err, host.saved)
		}

		cancel()
	}
}

// The run before got killed after its work, and before it could say so.
func TestUpdateAfterAStop(t *testing.T) {
	t.Parallel()

	host := newHost(newest, newest)
	host.saved = update.Record{
		LastRun: host.now, Error: "stopped", Release: newest, Failures: 1,
		RetryAt: host.now.Add(10 * time.Minute),
	}

	version, err := on(host).Update(t.Context())
	if err != nil || version != newest || slices.Contains(host.calls, verify) ||
		host.saved != succeeded(host.now) {
		t.Errorf("after it: %q, %v, %q, saved %+v", version, err, host.calls, host.saved)
	}
}

// Each link moves only forwards. Afterwards there's nothing left to update.
func TestUpdateMovesEachLink(t *testing.T) {
	t.Parallel()

	for _, test := range [][4]string{
		{"v3", "v3", "v3", "v3"}, {"v1", "v3", newest, "v3"}, {"v3", "v1", "v3", newest},
	} {
		host := newHost(test[0], test[1])
		version, err := on(host).Update(t.Context())

		status, checkErr := on(host).Check(t.Context())
		if err != nil || version != test[2] || host.current != test[2] ||
			host.updater != test[3] || checkErr != nil || status.Update {
			t.Errorf("%q: %q, %v, then %+v, %v", test, version, err, status, checkErr)
		}
	}
}

func TestUpdateWithoutHistory(t *testing.T) {
	t.Parallel()

	_, err := on(newHost("", "")).Update(t.Context())
	if !errors.Is(err, update.ErrNotInstalled) {
		t.Errorf("before an install: %v", err)
	}

	// A clock that was years ahead, and a version that's already unpacked.
	host := newHost("v1", newest)
	host.saved.Release, host.saved.RetryAt = newest, host.now.Add(9000*time.Hour)

	version, err := on(host).Update(t.Context())
	if err != nil || version != newest || slices.Contains(host.calls, "download") {
		t.Errorf("a wrong clock: %q, %v, %q", version, err, host.calls)
	}
}
