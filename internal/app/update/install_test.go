// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package update_test

import (
	"errors"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/update"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/app/update:update_test --test_arg=-rapid.seed=SEED

// Whatever is installed, and wherever earlier runs stopped, no run does something
// that isn't allowed yet, or moves a link back. The first run that nothing stops
// finishes the work.
func TestInstallAfterStops(t *testing.T) {
	t.Parallel()

	steps := rapid.SampledFrom([]string{
		"lock", list, clean, verify, download, current, updater, useCurrent, useUpdater,
		"link afakt", "link afaktup",
	})
	version := rapid.SampledFrom([]string{"", "v1", newest, "v3"})

	rapid.Check(t, func(run *rapid.T) {
		host := newHost(version.Draw(run, current), version.Draw(run, updater))

		for _, step := range rapid.SliceOfN(steps, 0, 4).Draw(run, "stops") {
			host.failAt, host.failLate = step, rapid.Bool().Draw(run, "late")
			install(run, host)
		}

		// A repair downloads even a release that's there, but none that no link
		// would lead to.
		wanted := host.current <= newest || host.updater < newest
		host.failAt, host.installed = "", false
		install(run, host)

		if host.installed != wanted || !host.ready || !host.updaterReady || host.current < newest ||
			host.updater < newest {
			run.Fatalf("the run that nothing stopped left %+v", host)
		}
	})
}

// install checks what holds for every run.
func install(run *rapid.T, host *host) {
	before := *host
	host.calls = nil

	version, err := on(host).Install(run.Context())
	// What a cleanup leaves is no failure.
	stopped := host.failAt != clean && slices.Contains(host.calls, host.failAt)

	if (err != nil) != stopped || err == nil && version != host.current ||
		host.busy || len(host.wrong) > 0 ||
		wrongMove(before.current, host.current) || wrongMove(before.updater, host.updater) {
		run.Fatalf("stopped: %t, but %q, %v: from %+v to %+v", stopped, version, err, before, host)
	}
}

func wrongMove(from, to string) bool { return to != from && (to != newest || from > newest) }

// Each link moves only forwards, whatever the other one does.
func TestInstallMovesEachLink(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ current, updater, failAt, wantCurrent, wantUpdater string }{
		{"v1", "v3", "", newest, "v3"},
		{"v3", "v1", "", "v3", newest},
		{"v1", "v1", useCurrent, "v1", newest}, // A broken afakt.
	} {
		host := newHost(test.current, test.updater)
		host.failAt = test.failAt

		_, err := on(host).Install(t.Context())
		if errors.Is(err, errFake) != (test.failAt != "") ||
			host.current != test.wantCurrent || host.updater != test.wantUpdater {
			t.Errorf("%+v: %v, now %q and %q", test, err, host.current, host.updater)
		}
	}
}

func TestInstallKeepsForeignFiles(t *testing.T) {
	t.Parallel()

	host := newHost("", "")
	host.foreign = []string{"/bin/afakt"}

	_, err := on(host).Install(t.Context())
	if !errors.Is(err, update.ErrForeign) || len(host.calls) > 0 {
		t.Errorf("%v, calls %q", err, host.calls)
	}
}

func TestFirstInstallLinksAfaktBeforeUpdaterTrial(t *testing.T) {
	t.Parallel()

	host := newHost("", "")
	host.failAt = useUpdater
	host.stop = func() {
		if !host.ready {
			t.Error("afakt is missing during the afaktup trial")
		}
	}

	_, err := on(host).Install(t.Context())
	if !errors.Is(err, errFake) || host.current != newest || host.updater != "" ||
		!host.ready || host.updaterReady {
		t.Errorf("after the afaktup trial failed: %v, %+v", err, host)
	}
}
