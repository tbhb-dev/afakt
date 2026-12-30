// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package update_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	_ "time/tzdata" // Windows has no zone data of its own.

	update "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/app"
	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
)

// succeeded is what a run at now remembers, when nothing went wrong.
func succeeded(now time.Time) release.Record {
	return release.Record{LastRun: now} //nolint:exhaustruct_v5 // Nothing went wrong.
}

// Whatever releases come, however runs fail, get interrupted or killed, and however
// the clock jumps: a release that failed isn't tried again before its time, no other
// one waits, no wait is longer than an hour, no link moves back, and no command is
// added. An update downloads a version that's there only at its second try. With a
// run every 5 minutes that nothing stops, the work is done within an hour.
func TestUpdateRuns(t *testing.T) {
	t.Parallel()

	steps := rapid.SampledFrom([]string{
		"", list, sign, verify, stage, download, add,
		tryCurrent, tryUpdater, useCurrent, useUpdater,
	})
	links := rapid.SampledFrom([]string{"v1", newest, "v3"})
	jumps := rapid.SampledFrom([]time.Duration{
		0, time.Second, 10 * time.Minute, time.Hour, -2 * time.Hour, -time.Minute,
	})

	rapid.Check(t, func(run *rapid.T) {
		host := newHost(links.Draw(run, current), links.Draw(run, updater))

		var want release.Record // What has to wait.

		for range rapid.IntRange(1, 12).Draw(run, "runs") {
			host.now = host.now.Add(jumps.Draw(run, "clock"))
			if host.listed < "v9" && rapid.Bool().Draw(run, "publish") {
				host.listed, host.installed = "v"+string(host.listed[1]+1), false
			}

			host.failAt = steps.Draw(run, "step")
			how := rapid.SampledFrom([]string{fail, interrupt, "kill"}).Draw(run, "how")
			want = step(run, host, want, how)
		}

		host.failAt = ""

		_, err := on(host).Update(run.Context())
		for i := 0; err != nil && i < 12; i++ {
			host.now = host.now.Add(5 * time.Minute)
			_, err = on(host).Update(run.Context())
		}

		if err != nil || host.current < host.listed || host.updater < host.listed {
			run.Fatalf("after an hour: %v, %+v", err, host)
		}
	})
}

// step makes one run, checks what holds for it, and returns what waits afterwards.
//
//nolint:cyclop,gocognit // One case for each way that a run can end.
func step(run *rapid.T, host *host, want release.Record, how string) release.Record {
	ctx, cancel := context.WithCancel(run.Context())
	defer cancel()

	host.stop = map[string]func(){
		fail: func() {}, interrupt: cancel, "kill": func() { panic(how) },
	}[how]
	before := *host
	host.calls = nil
	moves := host.listed > host.current || host.listed > host.updater
	wait := want.RetryAt.Sub(host.now)
	due := wait <= 0 || wait > time.Hour // A longer one comes from a wrong clock.
	waiting := moves && want.Release == host.listed && !due

	var err error

	func() {
		defer func() { _ = recover() }() // The record stays as the killed run left it.

		_, err = on(host).Update(ctx)
	}()

	hit := slices.Contains(host.calls, host.failAt)
	worked := slices.Contains(host.calls, clean)

	switch {
	case host.current < before.current || host.updater < before.updater || !host.tidy() ||
		host.added() || worked && wrongDownload(host, &before, want):
		run.Fatalf("%v: calls %q from %+v", err, host.calls, before)
	case waiting || hit && how == interrupt:
		if host.saved != before.saved ||
			waiting && (worked || !hit && !errors.Is(err, update.ErrWaiting)) {
			run.Fatalf("waiting %t: %v, %q, saved %+v", waiting, err, host.calls, host.saved)
		}
	case hit && host.failAt == list: // What has to wait stays as it was.
	case worked != moves || !hit && (err != nil || host.saved != succeeded(host.now)):
		run.Fatalf("%v: calls %q, saved %+v", err, host.calls, host.saved)
	case !hit:
		return succeeded(time.Time{})
	default:
		if want.Release != host.listed {
			want.Release, want.Failures = host.listed, 0
		}

		want.RetryAt = host.now.Add([]time.Duration{
			10 * time.Minute, 20 * time.Minute, 40 * time.Minute, time.Hour,
		}[min(want.Failures, 3)])
		want.Failures++

		got := host.saved
		got.LastRun, got.Error = time.Time{}, ""

		if got != want || host.saved.Error == "" {
			run.Fatalf("saved %+v, want %+v", host.saved, want)
		}
	}

	return want
}

// wrongDownload reports whether a run that worked checked a release that it
// didn't need, or left out one that it did, or didn't download what passed.
func wrongDownload(after, before *host, record release.Record) bool {
	checked := slices.Contains(after.calls, sign)
	passed := checked && !slices.Contains([]string{sign, verify, stage}, after.failAt)

	return checked != downloads(before, record) ||
		slices.Contains(after.calls, download) != passed
}

func downloads(before *host, record release.Record) bool {
	return !before.has(before.listed) || record.Release == before.listed && record.Failures == 1
}

func TestUpdateWaitsLongerEachTime(t *testing.T) {
	t.Parallel()

	host := newHost("v1", "v1")
	host.failAt = download
	host.now = host.now.In(time.FixedZone("EST", -5*60*60)) // The computer's, not UTC.

	for _, minutes := range []int{10, 20, 40, 60, 60} {
		_, failed := on(host).Update(t.Context())
		host.now, host.calls = host.now.Add(time.Duration(minutes)*time.Minute-time.Second), nil

		// Only the list says whether there's a newer one.
		_, early := on(host).Update(t.Context())
		at := ", at " + host.saved.RetryAt.In(host.now.Location()).Format("15:04 MST")

		if !errors.Is(failed, errFake) || !errors.Is(early, update.ErrWaiting) ||
			slices.Contains(host.calls, sign) || !strings.Contains(early.Error(), at) {
			t.Fatalf("before %d minutes: %v, then %v, %q", minutes, failed, early, host.calls)
		}

		host.now = host.now.Add(time.Second)
	}
}

// The command's time limit is no interrupt, so the release has to wait.
func TestUpdateRemembersAfterItsTimeIsUp(t *testing.T) {
	t.Parallel()

	host := newHost("v1", "v1")
	host.failAt = download
	updater := on(host)
	updater.Limit = func(ctx context.Context) (context.Context, context.CancelFunc) {
		return context.WithTimeout(context.WithValue(ctx, bounded{}, true), 0)
	}

	_, err := updater.Update(t.Context())
	if !errors.Is(err, errFake) || !host.tidy() || host.saved.Failures != 1 ||
		!strings.Contains(host.saved.Error, errFake.Error()) {
		t.Errorf("%v: saved %+v, wrong %q", err, host.saved, host.wrong)
	}
}

// Only the release that failed waits.
func TestNewerReleaseDoesNotWait(t *testing.T) {
	t.Parallel()

	host := newHost("v1", "v1")
	host.saved = release.Record{
		LastRun: host.now, Error: broken, Release: newest, Failures: 7,
		RetryAt: host.now.Add(time.Hour),
	}
	host.listed, host.failAt = "v3", tryUpdater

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
	host.failAt = download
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
		failAt string
		// Whether to interrupt, and whether an earlier try of the release failed.
		stop, waiting bool
		message       string
		wait          bool // Now it waits.
	}{
		"no network":             {list, false, false, "fake", false},
		"no network in a wait":   {list, false, true, broken, true},
		"interrupted at first":   {list, true, false, "", false},
		"interrupted in a trial": {tryUpdater, true, false, "", false},
		"a broken afaktup":       {tryUpdater, false, false, "update to v2: fake", true},
	} {
		ctx, cancel := context.WithCancel(t.Context())
		host := newHost("v1", "v1")
		host.failAt = test.failAt

		if test.stop {
			host.stop = cancel
		}

		if test.waiting {
			host.saved.Error, host.saved.Release = broken, newest
			host.saved.RetryAt = host.now.Add(time.Minute)
		}

		_, err := on(host).Update(ctx)
		// Only an interrupted try says so, whatever its trial reports.
		if err == nil || errors.Is(err, context.Canceled) != (name == "interrupted in a trial") ||
			host.saved.Error != test.message || host.saved.RetryAt.IsZero() == test.wait {
			t.Errorf("%s: %v, saved %+v", name, err, host.saved)
		}

		cancel()
	}
}

// The run before got killed after its work, and before it could say so. A time that
// a wrong clock left holds nothing up either.
func TestUpdateAfterAStop(t *testing.T) {
	t.Parallel()

	for current, ahead := range map[string]time.Duration{
		newest: 10 * time.Minute, // Killed after its work.
		"v1":   9000 * time.Hour, // A wrong clock.
	} {
		host := newHost(current, newest)
		host.saved = release.Record{
			LastRun: host.now, Error: "stopped", Release: newest, Failures: 1,
			RetryAt: host.now.Add(ahead),
		}

		// Only the wrong clock case still needs work. Its second try repairs the version.
		version, err := on(host).Update(t.Context())

		downloaded := slices.Contains(host.calls, download)
		if err != nil || version != newest || downloaded != (current != newest) ||
			host.saved != succeeded(host.now) {
			t.Errorf("%s: %q, %v, %q, saved %+v", current, version, err, host.calls, host.saved)
		}
	}
}

// Each link moves only forwards. Afterwards there's nothing left to update. Before
// the first install, an update moves none. It adds no command, whether a person
// removed it or has a file of their own in its place.
func TestUpdateMovesEachLink(t *testing.T) {
	t.Parallel()

	_, early := on(newHost("", "")).Update(t.Context())
	if !errors.Is(early, update.ErrNotInstalled) {
		t.Errorf("before an install: %v", early)
	}

	for _, test := range [][4]string{
		{"v3", "v3", "v3", "v3"}, {"v1", "v3", newest, "v3"}, {"v3", "v1", "v3", newest},
	} {
		for _, foreign := range [][]string{nil, {"/bin/afakt"}} {
			host := newHost(test[0], test[1]) // Without either command.
			host.foreign = foreign
			version, err := on(host).Update(t.Context())

			status, checkErr := on(host).Check(t.Context())

			links := [2]string{host.current, host.updater}
			if err != nil || version != test[2] || links != [2]string{test[2], test[3]} ||
				checkErr != nil || status.Update || host.added() {
				t.Errorf("%q, %q: %q, %v, then %+v, %v, %q",
					test, foreign, version, err, status, checkErr, host.calls)
			}
		}
	}
}

func TestUpdateStopsWhenUpdaterCannotBeRead(t *testing.T) {
	t.Parallel()

	host := newHost("v3", "v3")
	host.failAt = updater

	_, err := on(host).Update(t.Context())
	if !errors.Is(err, errFake) || host.current != "v3" || host.updater != "v3" {
		t.Fatalf("with an unreadable updater: %v, %+v", err, host)
	}

	for _, call := range []string{list, download, clean} {
		if slices.Contains(host.calls, call) {
			t.Fatalf("with an unreadable updater, the run continued to %s", call)
		}
	}

	host.failAt, host.updater = "", ""

	_, err = on(host).Update(t.Context())
	if err != nil || host.current != "v3" || host.updater != newest ||
		!slices.Contains(host.calls, download) {
		t.Errorf("with a missing updater: %v, %+v", err, host)
	}
}

func TestUpdateStopsWhenVersionCannotBeRead(t *testing.T) {
	t.Parallel()

	host := newHost("v1", "v1")
	host.failAt = "has"

	_, err := on(host).Update(t.Context())
	if !errors.Is(err, errFake) || host.current != "v1" || host.updater != "v1" ||
		slices.Contains(host.calls, download) || slices.Contains(host.calls, clean) {
		t.Errorf("with an unreadable version: %v, %+v", err, host)
	}
}

// New York's clocks go back on this day, so 01:05 comes twice, an hour apart.
func TestUpdateShowsRetryWaitAndZone(t *testing.T) {
	t.Parallel()

	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}

	first := time.Date(2026, time.November, 1, 5, 5, 0, 0, time.UTC)
	second := first.Add(time.Hour)

	for _, test := range []struct {
		retry time.Time
		wait  time.Duration
		want  string
	}{
		{first, 4*time.Minute + time.Second, "tries again in 5 minutes, at 01:05 EDT"},
		{second, 4*time.Minute + time.Second, "tries again in 5 minutes, at 01:05 EST"},
		{second, time.Second, "tries again in 1 minute, at 01:05 EST"},
	} {
		host, retry := newHost("v1", "v1"), test.retry
		host.now = retry.Add(-test.wait).In(zone)
		host.saved = release.Record{
			LastRun: retry.Add(-10 * time.Minute), Error: broken, Release: newest,
			Failures: 1, RetryAt: retry,
		}
		before := host.saved

		_, err := on(host).Update(t.Context())
		if !errors.Is(err, update.ErrWaiting) || !strings.HasPrefix(err.Error(), test.want) ||
			!strings.Contains(err.Error(), `"afaktup install" tries now`) ||
			!strings.HasSuffix(err.Error(), broken) || host.saved != before {
			t.Errorf("with %v left: %v, saved %+v", test.wait, err, host.saved)
		}
	}
}
