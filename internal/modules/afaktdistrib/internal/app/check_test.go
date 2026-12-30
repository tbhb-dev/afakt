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

	update "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/app"
	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
)

// newest is the listed release.
const newest = "v2"

// platform is the system that the updater runs on.
const platform = "linux_amd64"

// The calls that a host records.
const (
	current = "current"
	updater = "updater"
	list    = "list"
	sign    = "signature"
	verify  = "verify"
	stage   = "stage"
	add     = "add"
	unstage = "clear"

	clean      = "clean"
	tryCurrent = "try current"
	tryUpdater = "try updater"
	useCurrent = "use current"
	useUpdater = "use updater"
	linkAfakt  = "link current"
	linkUp     = "link updater"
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
	saved            release.Record
	now              time.Time
	every            time.Duration // The interval of the enabled updater.

	foreign                          []string
	hidden                           string
	busy, verified, installed, ready bool
	staged, downloaded, updaterReady bool
	tried                            release.Program // It passed, and isn't in use yet.
	told                             []string
	wrong                            []string // What a caller must never do.
	expire                           func()   // The newest limit passes, as in a long download.
}

// bounded marks the context of a step that has a limit.
type bounded struct{}

var errOutlasted = errors.New("the download outlasted the limit")

func (h *host) Newest(ctx context.Context) (release.Release, error) {
	h.step(ctx, list)

	var listed release.Release

	listed.Version = h.listed
	listed.Platforms = map[string]release.Platform{platform: {Address: "", Digest: "", Size: 7}}

	return listed, h.call(list)
}

func (h *host) Foreign(context.Context) []string { return h.foreign }

func (h *host) Clean(context.Context, string) error { return h.do(clean, true, func() {}) }

func (h *host) LinkedHere(_ context.Context, program release.Program) (string, error) {
	if program == release.Updater {
		return h.updater, h.call(updater)
	}

	return h.current, h.call(current)
}

// Has knows the listed version's folder, and those that the links lead to.
func (h *host) Has(_ context.Context, version string) (bool, error) {
	return h.has(version), h.call("has")
}

func (h *host) Load(context.Context) release.Record { return h.saved }

func (h *host) Enable(_ context.Context, every time.Duration) (string, error) {
	h.every = every

	return "a note", h.call("enable")
}

func (h *host) Disable(context.Context) error { return h.call("disable") }

func (h *host) Save(ctx context.Context, record release.Record) error {
	return h.do("save", ctx.Err() == nil, func() { h.saved = record })
}

func (h *host) Signature(ctx context.Context, _ release.Release, system string) ([]byte, error) {
	h.step(ctx, sign)

	return []byte("of " + system), h.call(sign)
}

// Verify also runs in a check, which takes no lock.
func (h *host) Verify(
	_ context.Context, _ release.Release, system string, signature []byte,
) error {
	if system != platform || string(signature) != "of "+platform {
		h.wrong = append(h.wrong, verify)
	}

	err := h.call(verify)
	h.verified = err == nil

	return err
}

//nolint:ireturn // As the port does.
func (h *host) Lock(ctx context.Context, _ update.Notices) (update.Lock, error) {
	h.step(ctx, "lock")

	err := h.call("lock")
	h.busy, h.verified, h.tried = err == nil, false, ""

	return h, err
}

func (h *host) Unlock(ctx context.Context) {
	if ctx.Err() != nil || h.staged {
		h.wrong = append(h.wrong, "unlock")
	}

	h.busy = false
}

//nolint:ireturn // As the port does.
func (h *host) Stage(ctx context.Context) (update.Stage, error) {
	h.step(ctx, stage)

	h.downloaded = false
	err := h.do(stage, h.verified, func() {})
	h.staged = err == nil

	return h, err
}

func (h *host) Path() string { return "bundle" }

func (h *host) Archive(ctx context.Context, _ release.Release, system, path string) error {
	h.step(ctx, download)
	h.expire()

	allowed := h.staged && system == platform && path == h.Path()

	return h.do(download, allowed, func() { h.downloaded = h.failAt != download })
}

func (h *host) Add(ctx context.Context, version string) error {
	h.step(ctx, add)

	return h.do(add, h.downloaded && version == h.listed, func() { h.installed = true })
}

func (h *host) Clear(ctx context.Context) {
	if ctx.Err() != nil {
		h.wrong = append(h.wrong, unstage)
	}

	h.calls, h.staged = append(h.calls, unstage), false
}

func (h *host) Try(ctx context.Context, program release.Program, version string) error {
	h.step(ctx, "try")
	h.tried = ""

	err := h.do("try "+string(program), h.has(version), func() {})
	if err == nil {
		h.tried = program
	}

	return err
}

func (h *host) Use(_ context.Context, program release.Program, version string) error {
	return h.do("use "+string(program), h.tried == program, func() {
		if program == release.Updater {
			h.updater = version
		} else {
			h.current = version
		}
	})
}

// Link adds a command. With something in the way of either one, it adds none.
func (h *host) Link(ctx context.Context, program release.Program) error {
	h.step(ctx, "link")

	name, allowed, made := "link "+string(program), h.current != "", &h.ready
	if program == release.Updater {
		allowed, made = h.updater != "", &h.updaterReady
	}

	if len(h.foreign) > 0 {
		h.calls = append(h.calls, name)

		return update.ErrForeign
	}

	return h.do(name, allowed, func() { *made = true })
}

func (h *host) Hidden(_ context.Context, path string) string {
	if path != "/bin" || !h.ready {
		h.wrong = append(h.wrong, "hidden")
	}

	return h.hidden
}

func (h *host) Waiting(context.Context) { h.wrong = append(h.wrong, "waiting") }

func (h *host) Downloading(_ context.Context, version string, size int64) {
	if !h.verified || h.staged || version != h.listed || size != 7 {
		h.wrong = append(h.wrong, "downloading")
	}

	h.calls = append(h.calls, "downloading")
}

func (h *host) Warning(_ context.Context, text string) { h.told = append(h.told, text) }

func (h *host) limit(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(context.WithValue(ctx, bounded{}, true))
	h.expire = func() { cancel(errOutlasted) }

	return ctx, func() { cancel(nil) }
}

// step looks at the context of a step. Each has a limit that hasn't passed, apart
// from a download, which has none.
func (h *host) step(ctx context.Context, name string) {
	limited := ctx.Value(bounded{}) != nil
	if limited == (name == download) || errors.Is(context.Cause(ctx), errOutlasted) {
		h.wrong = append(h.wrong, "limit of "+name)
	}
}

// tidy reports whether a run did nothing wrong, and left no lock and no download.
func (h *host) tidy() bool { return !h.busy && !h.staged && len(h.wrong) == 0 }

func (h *host) warned() bool { return len(h.told) > 0 }

// added reports whether there's a command now.
func (h *host) added() bool { return h.ready || h.updaterReady }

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
		stop: func() {}, expire: func() {}, now: time.Unix(1_800_000_000, 0).UTC(),
	}
}

func on(host *host) update.Updater {
	return update.Updater{
		Releases: host, Bundles: host, Verifier: host, Installation: host, State: host,
		Schedule: host, Notices: host, Platform: platform, Path: "/bin",
		Now: func() time.Time { return host.now }, Limit: host.limit,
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
		"no signature":       {newHost("v1", "v1"), sign, true},
		"no list":            {newHost("v1", "v1"), list, false},
		"unreadable current": {newHost("v1", "v1"), current, false},
		"unreadable updater": {newHost("v1", "v1"), updater, false},
	} {
		test.host.failAt = test.failAt

		var want release.Status
		if test.failAt == "" || test.failAt == verify || test.failAt == sign {
			want = release.Status{
				Current: test.host.current, Updater: test.host.updater, Newest: newest,
				Update: test.update,
			}
		}

		status, err := on(test.host).Check(t.Context())
		if errors.Is(err, errFake) != (test.failAt != "") || status != want {
			t.Errorf("%s: %+v, %v, want %+v", name, status, err, want)
		}

		// Only an update needs its signature checked.
		if slices.Contains(test.host.calls, sign) != test.update || len(test.host.wrong) > 0 {
			t.Errorf("%s: calls %q", name, test.host.calls)
		}
	}
}

// Only a valid version can be compared, and a name for a folder.
func TestInvalidNewestVersion(t *testing.T) {
	t.Parallel()

	for version, want := range map[string]string{
		"v999\ninvalid":                `invalid release version: "v999\ninvalid"`,
		"":                             `invalid release version: ""`,
		"1.2.3":                        `invalid release version: "1.2.3"`,
		"x" + strings.Repeat("y", 200): `invalid release version: "x` + strings.Repeat("y", 99) + `"`,
	} {
		for name, run := range map[string]func(update.Updater, context.Context) (string, error){
			"check": func(u update.Updater, ctx context.Context) (string, error) {
				status, err := u.Check(ctx)

				return status.Newest, err
			},
			"install": update.Updater.Install,
			"update":  update.Updater.Update,
		} {
			host := newHost("v1", "v1")
			host.listed = version

			_, err := run(on(host), t.Context())
			if err == nil || err.Error() != name+": "+want {
				t.Errorf("%s with %q: %v", name, version, err)
			}

			for _, call := range []string{clean, sign, download, tryCurrent} {
				if slices.Contains(host.calls, call) {
					t.Errorf("%s with %q: calls %q", name, version, host.calls)
				}
			}
		}
	}
}
