// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package update_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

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

	clean      = "clean"
	useCurrent = "use current"
	useUpdater = "use updater"
)

// Words that more than one test uses.
const download, fail, interrupt, broken = "download", "fail", "interrupt", "broken"

var errFake = errors.New("fake")

// host is a computer with a list of one release. Its call named failAt fails.
type host struct {
	listed           string
	current, updater string
	calls            []string
	failAt           string
	failLate         bool   // The call named failAt fails after its work.
	stop             func() // What else happens at failAt: an interrupt or a kill.
	saved            update.Record
	now              time.Time

	foreign                          []string
	busy, verified, installed, ready bool
	updaterReady                     bool
	wrong                            []string // What a caller must never do.

	scheduled string
	// handOver is what the other afaktup does, while nobody holds the lock.
	handOver func() error
	said     []string
}

// listedRelease keeps its version when the list moves on, as a real one does.
type listedRelease struct {
	*host

	version string
}

func (r listedRelease) Version() string { return r.version }

// Newer is false without a version, so only Check itself can find that one is missing.
func (r listedRelease) Newer(version string) bool { return version != "" && r.version > version }

//nolint:ireturn // As the port does.
func (h *host) Newest(context.Context) (update.Release, error) {
	return listedRelease{h, h.listed}, h.call(list)
}

func (h *host) Foreign() []string                              { return h.foreign }
func (h *host) Clean(string)                                   { _ = h.do(clean, true, func() {}) }
func (h *host) Current() (string, error)                       { return h.current, h.call(current) }
func (h *host) Updater() (string, error)                       { return h.updater, h.call(updater) }

// Has knows the listed version's folder, and those that the links lead to.
func (h *host) Has(version string) (bool, error) {
	return h.has(version), h.call("has")
}

func (h *host) Load() update.Record { return h.saved }

func (h *host) Scheduled() (string, error) { return h.scheduled, h.call("scheduled") }

func (h *host) UseScheduled(version string) error {
	return h.do("use scheduled", h.has(version), func() { h.scheduled = version })
}

func (h *host) HandOver(_ context.Context, version string) error {
	err := h.call("hand over to " + version)
	if h.busy {
		h.wrong = append(h.wrong, "a hand-over with the lock")
	}

	if err == nil {
		err = h.handOver()
	}

	return err
}

func (h *host) Enable(context.Context) (string, error) { return "a note", h.call("enable") }
func (h *host) Disable(context.Context) error          { return h.call("disable") }

func (h *host) Save(record update.Record) error {
	return h.do("save", true, func() { h.saved = record })
}

func (h *host) Verify(context.Context) error {
	return h.do(verify, true, func() { h.verified = true })
}

func (h *host) Lock(context.Context) (func(), error) {
	err := h.call("lock")
	h.busy, h.verified = err == nil, false

	return func() { h.busy = false }, err
}

func (h *host) Install(context.Context) error {
	return h.do(download, h.verified, func() { h.installed = true })
}

func (h *host) UseCurrent(_ context.Context, version string) error {
	return h.do(useCurrent, h.has(version), func() { h.current = version })
}

func (h *host) UseUpdater(_ context.Context, version string) error {
	return h.do(useUpdater, h.has(version), func() { h.updater = version })
}

func (h *host) LinkCurrent() error {
	return h.do("link afakt", h.current != "", func() { h.ready = true })
}

func (h *host) LinkUpdater() error {
	return h.do("link afaktup", h.updater != "", func() { h.updaterReady = true })
}

func (h *host) has(version string) bool {
	return h.installed || h.current == version || h.updater == version
}

// do makes a change that needs the lock, and that only an earlier one may allow.
func (h *host) do(name string, allowed bool, change func()) error {
	if !allowed || !h.busy {
		h.wrong = append(h.wrong, name)
	}

	err := h.call(name)
	if err == nil || h.failLate {
		change()
	}

	return err
}

func (h *host) call(name string) error {
	h.calls = append(h.calls, name)
	if h.failAt == name {
		h.stop()

		return errFake
	}

	return nil
}

func newHost(current, updater string) *host {
	//nolint:exhaustruct_v5 // Nothing has happened yet.
	return &host{
		listed: newest, current: current, updater: updater,
		stop: func() {}, now: time.Unix(1_800_000_000, 0).UTC(),
	}
}

func on(host *host) update.Updater {
	return update.Updater{
		Releases: host, Programs: host, Folders: host, State: host, Schedule: host,
		Now:    func() time.Time { return host.now },
		Own:    "v0",
		Notice: func(text string) { host.said = append(host.said, text) },
	}
}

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
