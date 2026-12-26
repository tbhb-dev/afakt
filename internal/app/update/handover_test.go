// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package update_test

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// The scheduled afaktup v0 lets the installed v1 bring in v2 first. The schedule
// moves only if v1 did that, and the release arrives in the same run either way.
func TestHandOver(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		handOver func(*host) error
		moved    bool   // The schedule leads to v1 afterwards.
		said     string // Part of the one line, or nothing without it.
	}{
		"works": {func(h *host) error {
			h.current, h.updater, h.installed = newest, newest, true

			return nil
		}, true, ""},
		// The record of its failure would make v0 wait.
		"fails": {func(h *host) error {
			h.saved.Release, h.saved.Failures = newest, 1
			h.saved.RetryAt = h.now.Add(time.Hour)

			return errFake
		}, false, errFake.Error()},
		"does_nothing": {func(*host) error { return nil }, false, "without installing v2"},
		"ends_halfway": {func(h *host) error {
			h.current, h.installed = newest, true

			return errFake
		}, false, errFake.Error()},
		"moves_both_links_and_fails": {func(h *host) error {
			h.current, h.updater, h.installed = newest, newest, true

			return errFake
		}, false, ""},
		"meets_a_newer_release": {func(h *host) error {
			h.current, h.updater, h.listed, h.installed = newest, newest, "v3", true

			return nil
		}, true, "a newer release arrived"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			here := newHost("v1", "v1")
			here.scheduled = "v0"
			here.handOver = func() error { return test.handOver(here) }

			version, err := on(here).Update(t.Context())

			want := "v0"
			if test.moved {
				want = "v1"
			}

			arrived(t, here, version, want, err)
			saidOnce(t, here.said, test.said)
		})
	}
}

// arrived checks that the run brought in the listed release after one hand-over,
// and left the schedule at want.
func arrived(t *testing.T, here *host, version, want string, err error) {
	t.Helper()

	if err != nil || version != here.listed || here.current != here.listed ||
		here.updater != here.listed || here.scheduled != want || len(here.wrong) > 0 {
		t.Errorf("%q, %v, %+v", version, err, here)
	}

	calls := slices.DeleteFunc(here.calls, func(call string) bool {
		return !strings.HasPrefix(call, "hand over")
	})
	if len(calls) != 1 {
		t.Errorf("hand-overs: %q", calls)
	}
}

// saidOnce checks for one line with part, or for none without a part.
func saidOnce(t *testing.T, said []string, part string) {
	t.Helper()

	text := strings.Join(said, "\n")
	if len(said) > 1 || (part == "") != (text == "") || !strings.Contains(text, part) {
		t.Errorf("said %q, want %q", text, part)
	}
}

// Only the scheduled afaktup hands over, and only to one version that both links
// lead to.
func TestNoHandOver(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct{ scheduled, current, updater string }{
		"without_a_schedule":      {"", "v1", "v1"},
		"a_person_runs_updater":   {"v9", "v1", "v1"},
		"the_links_differ":        {"v0", "v0", "v1"},
		"nothing_but_own_version": {"v0", "v0", "v0"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			here := newHost(test.current, test.updater)
			here.scheduled = test.scheduled

			_, err := on(here).Update(t.Context())
			if err != nil || here.scheduled != test.scheduled || here.current != newest ||
				slices.ContainsFunc(here.calls, func(call string) bool {
					return strings.HasPrefix(call, "hand over")
				}) {
				t.Errorf("%v, %+v", err, here)
			}
		})
	}
}
