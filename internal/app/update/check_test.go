// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package update_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/app/update"
)

// newest is the listed release.
const newest = "v2"

// The calls that a host records.
const (
	current = "current"
	updater = "updater"
	list    = "list"
	verify  = "verify"
)

var errFake = errors.New("fake")

// host is a computer with a list of one release. Its call named failAt fails.
type host struct {
	current, updater string
	calls            []string
	failAt           string
}

//nolint:ireturn // As the port does.
func (h *host) Newest(context.Context) (update.Release, error) { return h, h.call(list) }
func (h *host) Version() string                                { return newest }
func (h *host) Verify(context.Context) error                   { return h.call(verify) }
func (h *host) Current() (string, error)                       { return h.current, h.call(current) }
func (h *host) Updater() (string, error)                       { return h.updater, h.call(updater) }

// Newer is false without a version, so only Check itself can find that one is missing.
func (h *host) Newer(version string) bool { return version != "" && newest > version }

func (h *host) call(name string) error {
	h.calls = append(h.calls, name)
	if h.failAt == name {
		return errFake
	}

	return nil
}

func newHost(current, updater string) *host {
	return &host{current: current, updater: updater, calls: nil, failAt: ""}
}

func on(host *host) update.Updater { return update.Updater{Releases: host, Programs: host} }

func TestCheck(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		host   *host
		failAt string
		update bool
	}{
		"nothing installed":  {newHost("", ""), "", true},
		"up to date":         {newHost("v2", "v2"), "", false},
		"old afakt":          {newHost("v1", "v2"), "", true},
		"old afaktup":        {newHost("v2", "v1"), "", true},
		"no afakt":           {newHost("", "v2"), "", true},
		"no afaktup":         {newHost("v2", ""), "", true},
		"an older list":      {newHost("v3", "v3"), "", false},
		"afaktup is newer":   {newHost("v1", "v3"), "", true},
		"afakt is newer":     {newHost("v3", "v1"), "", true},
		"can't verify it":    {newHost("v1", "v1"), verify, true},
		"no list":            {newHost("v1", "v1"), list, false},
		"unreadable current": {newHost("v1", "v1"), current, false},
		"unreadable updater": {newHost("v1", "v1"), updater, false},
	} {
		test.host.failAt = test.failAt

		var want update.Status
		if test.failAt == "" || test.failAt == verify {
			want = update.Status{
				Current: test.host.current, Updater: test.host.updater, Newest: newest,
				Update: test.update,
			}
		}

		status, err := on(test.host).Check(t.Context())
		if errors.Is(err, errFake) != (test.failAt != "") || status != want {
			t.Errorf("%s: %+v, %v, want %+v", name, status, err, want)
		}

		// Only an update needs its signature checked.
		if slices.Contains(test.host.calls, verify) != test.update {
			t.Errorf("%s: calls %q", name, test.host.calls)
		}
	}
}
