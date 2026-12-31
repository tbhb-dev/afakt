// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package update_test

import (
	"errors"
	"slices"
	"testing"

	"pgregory.net/rapid"

	update "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/app"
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
		"lock", list, clean, sign, verify, stage, download, add, current, updater,
		tryCurrent, tryUpdater, useCurrent, useUpdater, linkAfakt, linkUp,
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
		// It also clears an earlier failure, after whatever download.
		host.failAt, host.installed, host.saved.Error = "", false, broken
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
	host.calls, host.told = nil, nil

	version, err := on(host).Install(run.Context())
	// What a cleanup leaves is no failure.
	stopped := host.failAt != clean && slices.Contains(host.calls, host.failAt)

	if (err != nil) != stopped || err == nil && version != host.current ||
		!host.tidy() || host.warned() != (host.failAt == clean && slices.Contains(host.calls, clean)) ||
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
		{"v1", "v1", tryCurrent, "v1", newest}, // A broken afakt.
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
	host.failAt = tryUpdater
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

// Nothing large is downloaded before the signature is right, and the place of the
// download is empty again afterwards.
func TestInvalidSignatureNeverDownloads(t *testing.T) {
	t.Parallel()

	steps := []string{sign, verify, "downloading", stage, download, add, unstage}

	for failAt, want := range map[string][]string{
		"": steps, sign: steps[:1], verify: steps[:2], stage: steps[:4],
		download: {sign, verify, "downloading", stage, download, unstage}, add: steps,
	} {
		host := newHost("v1", "v1")
		host.failAt = failAt

		_, err := on(host).Install(t.Context())

		got := slices.DeleteFunc(slices.Clone(host.calls), func(call string) bool {
			return !slices.Contains(steps, call)
		})
		if errors.Is(err, errFake) != (failAt != "") || !slices.Equal(got, want) ||
			(host.current == newest) != (failAt == "") || len(host.wrong) > 0 {
			t.Errorf("failed at %q: %v, calls %q, wrong %q", failAt, err, got, host.wrong)
		}
	}
}

// Without its command, afakt can't be hidden.
func TestInstallWarnsOfAnotherAfakt(t *testing.T) {
	t.Parallel()

	for failAt, want := range map[string][]string{"": {"another one"}, linkAfakt: nil} {
		host := newHost("", "")
		host.failAt, host.hidden = failAt, "another one"

		_, err := on(host).Install(t.Context())
		if errors.Is(err, errFake) != (failAt != "") || !slices.Equal(host.told, want) {
			t.Errorf("failed at %q: %v, told %q", failAt, err, host.told)
		}
	}
}
