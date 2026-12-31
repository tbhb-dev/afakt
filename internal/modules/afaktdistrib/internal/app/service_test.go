// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package update_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	update "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/app"
)

func TestEnableUpdater(t *testing.T) {
	t.Parallel()

	enabled := newHost("v1", "v1")

	note, err := on(enabled).EnableUpdater(t.Context())
	if err != nil || note != "a note" || enabled.every != 5*time.Minute {
		t.Errorf("enable: %q, %v, every %s", note, err, enabled.every)
	}

	unreadable := func(link string) *host {
		host := newHost("v1", "v1")
		host.failAt = link

		return host
	}

	// Without either program, every run would fail.
	for _, test := range []struct {
		host *host
		want error
	}{
		{newHost("", ""), update.ErrNotInstalled},
		{newHost("", "v1"), update.ErrNotInstalled},
		{newHost("v1", ""), update.ErrNotInstalled},
		{unreadable(current), errFake},
		{unreadable(updater), errFake},
	} {
		_, err = on(test.host).EnableUpdater(t.Context())
		if !errors.Is(err, test.want) || slices.Contains(test.host.calls, "enable") {
			t.Errorf("%+v: %v, %v", test.host.calls, err, test.want)
		}
	}
}

// The schedule names the operation, so nothing goes before its error.
func TestScheduleError(t *testing.T) {
	t.Parallel()

	host := newHost("v1", "v1")
	host.failAt = "enable"

	_, err := on(host).EnableUpdater(t.Context())
	if err == nil || err.Error() != errFake.Error() {
		t.Errorf("enable: %v", err)
	}
}

func TestDisableUpdater(t *testing.T) {
	t.Parallel()

	host := newHost("v1", "v1")
	host.failAt = "disable"

	note, err := on(host).DisableUpdater(t.Context())
	if err == nil || err.Error() != errFake.Error() || note != "" {
		t.Errorf("disable: %q, %v", note, err)
	}

	host = newHost("v1", "v1")

	note, err = on(host).DisableUpdater(t.Context())
	if err != nil || note != "" || !slices.Equal(host.calls, []string{"disable"}) {
		t.Errorf("disable ok: %q, %v, %v", note, err, host.calls)
	}
}
