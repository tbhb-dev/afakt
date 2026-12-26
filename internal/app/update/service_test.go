// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package update_test

import (
	"errors"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/app/update"
)

func TestEnableUpdater(t *testing.T) {
	t.Parallel()

	note, err := on(newHost("v1", "v1")).EnableUpdater(t.Context())
	if err != nil || note != "a note" {
		t.Errorf("enable: %q, %v", note, err)
	}

	// Without either program, every run would fail.
	for _, host := range []*host{newHost("", ""), newHost("", "v1"), newHost("v1", "")} {
		_, err = on(host).EnableUpdater(t.Context())
		if !errors.Is(err, update.ErrNotInstalled) || slices.Contains(host.calls, "enable") {
			t.Errorf("half installed: %v, %v", host.calls, err)
		}
	}

	for _, link := range []string{current, updater} {
		host := newHost("v1", "v1")
		host.failAt = link

		_, err = on(host).EnableUpdater(t.Context())
		if !errors.Is(err, errFake) || slices.Contains(host.calls, "enable") {
			t.Errorf("unreadable %s: %v, %v", link, host.calls, err)
		}
	}

	host := newHost("v1", "v1")
	host.failAt = "enable"

	// The schedule names the operation, so nothing goes before its error.
	_, err = on(host).EnableUpdater(t.Context())
	if err == nil || err.Error() != errFake.Error() {
		t.Errorf("refused: %v", err)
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
