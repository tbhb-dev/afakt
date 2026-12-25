// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Share the cached archive fixture.

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/faults/faultstest"
)

// A wrong digest fails the launch before the supervisor, and so any guest,
// starts.
func TestWrongDigestStopsLaunch(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	reg.Intercept = wrongContent

	started := filepath.Join(t.TempDir(), "started")
	provider := standInProvider(t, reg, "touch '"+started+"'")

	var spec workload.WorkloadSpec

	spec.ImageRef = fixtureImage

	guest, err := provider.Launch(t.Context(), spec)
	if guest != nil || err == nil || !strings.Contains(err.Error(), "doesn't match its digest") {
		t.Fatalf("launched from wrong content: %v", err)
	}

	_, err = os.Stat(started)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("supervisor started: %v", err)
	}

	entries, err := os.ReadDir(provider.State)
	if err != nil || len(entries) != 0 {
		t.Fatalf("leftover state: %v, %v", entries, err)
	}
}

// A failed fetch leaves a managed workload free to launch again: it has no disk
// yet.
func TestFailedFetchManagedRetry(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	reg.Intercept = wrongContent

	started := filepath.Join(t.TempDir(), "started")
	provider := standInProvider(t, reg, "test -f boot/image && touch '"+started+"'")

	var spec workload.WorkloadSpec

	spec.ImageRef = fixtureImage
	spec.Labels = map[string]string{"afakt.workload": t.Name()}
	spec.Owner = workload.Owner{WorkloadID: t.Name(), Generation: 1}

	guest, err := provider.Launch(t.Context(), spec)
	if guest != nil || err == nil {
		t.Fatalf("launched from wrong content: %v", err)
	}

	for _, name := range []string{"managed", bootDir + "*"} {
		found, err := filepath.Glob(filepath.Join(provider.State, "*", name))
		if err != nil || len(found) != 0 {
			t.Fatalf("failed launch left %s: %v, %v", name, found, err)
		}
	}

	reg.Intercept = nil

	// The stand-in exits at once, so the launch stops after it starts.
	_, err = provider.Launch(t.Context(), spec)
	if !errors.Is(err, workload.ErrStopped) {
		t.Fatalf("retry: %v", err)
	}

	_, err = os.Stat(started)
	if err != nil {
		t.Fatalf("retry started no supervisor with images: %v", err)
	}
}

// Safety: after failed launches, the next one starts a supervisor of its own, also
// while a process that was forked meanwhile still has the owner lock's file open.
// That supervisor finds its boot files, however late it runs and whoever looks at
// the folder before. The real child and the real lock rule out a synctest bubble.
func TestLateSupervisorFindsBootFiles(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(draw *rapid.T) {
		late := newLateStart(t)

		for range rapid.IntRange(1, 3).Draw(draw, "failed launches") {
			late.fail(draw, rapid.IntRange(0, 200).Draw(draw, "copy closes after ms"))
		}

		ended := make(chan error, 1)

		go func() {
			_, err := late.provider.Launch(t.Context(), late.spec)
			ended <- err
		}()

		var gate *os.File

		select {
		case err := <-ended:
			draw.Fatalf("the launch ended and started no supervisor: %v", err)
		case gate = <-late.arrival():
		}

		defer func() { _ = gate.Close() }() // A failed check lets the supervisor go, too.

		adopted := late.disturb(draw)

		err := gate.Close() // Now the supervisor goes on.
		if err != nil {
			draw.Fatal(err)
		}

		err = <-ended
		_, statErr := os.Stat(late.found)

		if !errors.Is(err, workload.ErrStopped) || statErr != nil {
			draw.Fatalf("the late supervisor found no boot files: %v, %v", err, statErr)
		}

		for _, handle := range adopted {
			<-handle.done
		}
	})
}

// lateStart is a managed workload whose stand-in supervisor waits at a named pipe
// before it looks for its boot files.
type lateStart struct {
	provider    Provider
	spec        workload.WorkloadSpec
	reg         *fixtureRegistry
	gate, found string
}

func newLateStart(t *testing.T) lateStart {
	t.Helper()

	var late lateStart

	dir := t.TempDir()
	late.gate, late.found = filepath.Join(dir, "gate"), filepath.Join(dir, "found")
	late.reg = newFixtureRegistry(t)
	late.provider = standInProvider(t, late.reg,
		"read -r _ <'"+late.gate+"'; test -f boot/image && touch '"+late.found+"'")
	late.spec.ImageRef = fixtureImage
	late.spec.Labels = map[string]string{idLabel: "late"}
	late.spec.Owner = workload.Owner{WorkloadID: "late", Generation: 1}

	err := unix.Mkfifo(late.gate, privateFile)
	if err != nil {
		t.Fatal(err)
	}

	return late
}

// fail launches from wrong content. During the fetch, it copies the owner lock's
// open file, as a fork does, and closes the copy later, as a late exec does.
func (late lateStart) fail(draw *rapid.T, closes int) {
	copied := make(chan int, 1)
	late.reg.Intercept = func(writer http.ResponseWriter, request *http.Request, content []byte) bool {
		var want unix.Stat_t

		_ = unix.Stat(filepath.Join(late.provider.Folder("late"), ownerLock), &want)

		for number := 0; number < 1024 && len(copied) == 0; number++ {
			held, ok := copyOf(number, &want)
			if ok {
				copied <- held
			}
		}

		return wrongContent(writer, request, content)
	}

	_, err := late.provider.Launch(draw.Context(), late.spec)
	late.reg.Intercept = nil

	if err == nil || errors.Is(err, workload.ErrStopped) || len(copied) == 0 {
		draw.Fatalf("a launch from wrong content: %v, copies: %d", err, len(copied))
	}

	held := <-copied

	time.AfterFunc(time.Duration(closes)*time.Millisecond, func() { _ = unix.Close(held) })
}

// arrival opens the pipe, which waits until the stand-in supervisor opens it too.
func (late lateStart) arrival() <-chan *os.File {
	arrived := make(chan *os.File, 1)

	go func() {
		gate, _ := os.OpenFile(late.gate, os.O_WRONLY, 0)
		arrived <- gate
	}()

	return arrived
}

// disturb does what else can happen to the folder of a supervisor that's late: a
// look for a live one, and another launch, which adopts it.
func (late lateStart) disturb(draw *rapid.T) []*guest {
	dir := late.provider.Folder("late")

	var adopted []*guest

	events := rapid.SliceOfN(rapid.SampledFrom([]string{"look", "launch"}), 0, 4)
	for _, event := range events.Draw(draw, "while late") {
		if event == "look" {
			live, err := liveSupervisor(dir)
			if !live || err != nil {
				draw.Fatalf("a late supervisor isn't live: %v", err)
			}

			continue
		}

		handle := new(guest)
		handle.dir, handle.done, handle.owner = dir, make(chan struct{}), late.spec.Owner
		handle.logPath = late.provider.supervisorLog(dir) // The boot record names it.

		err := late.provider.start(draw.Context(), handle, late.spec)
		if handle.child != nil { // Nothing else would end it.
			_ = handle.child.Kill()
		}

		if err != nil || handle.child != nil {
			draw.Fatalf("a second launch didn't adopt the late supervisor: %v", err)
		}

		adopted = append(adopted, handle)
	}

	return adopted
}

// The caller gets the reason from the log, also after run --rm deleted that with
// the folder. It isn't [workload.ErrStopped], which makes `create` guess.
func TestLaunchGivesReason(t *testing.T) {
	t.Parallel()

	const reason = `the workload ended: container did not start: "mkdir /srv/app: no such file or directory"`

	provider := standInProvider(t, newFixtureRegistry(t),
		"echo '2026/12/24 01:02:03 serve: "+reason+"' >&2; rm -r \"$PWD\"; exit 1")

	var spec workload.WorkloadSpec

	spec.ImageRef = fixtureImage

	_, err := provider.Launch(t.Context(), spec)
	if err == nil || !strings.HasPrefix(err.Error(), reason+": its log is ") ||
		errors.Is(err, workload.ErrStopped) {
		t.Fatalf("launch: %v", err)
	}
}

// The log of a local workload starts with the faults of its launch. If the download
// fails, no log stays.
func TestLaunchLog(t *testing.T) {
	t.Parallel()

	const fault = `.*"fault":"image-registry-unreachable".*`

	for failures, want := range map[int32]string{
		// A busy machine can add records of further retries.
		1:  "^" + fault + `"handling".*\n(` + fault + `\n)*` + fault + `"ended".*\nsupervisor\n$`,
		99: "^$",
	} {
		var asked atomic.Int32 // The two images arrive at the same time.

		var spec workload.WorkloadSpec

		reg := newFixtureRegistry(t)
		reg.Intercept = func(writer http.ResponseWriter, _ *http.Request, _ []byte) bool {
			fails := asked.Add(1) <= failures
			if fails {
				writer.WriteHeader(http.StatusServiceUnavailable)
			}

			return fails
		}

		provider := standInProvider(t, reg, "echo supervisor")
		provider.Logs, spec.ImageRef = t.TempDir(), fixtureImage

		// The stand-in ends at once, so its log stays as the one of a failed start.
		_, err := provider.Launch(t.Context(), spec)

		logs, _ := filepath.Glob(filepath.Join(provider.Logs, "*"))
		log, _ := os.ReadFile(strings.Join(logs, "")) // At most one.

		named := err != nil && strings.Contains(err.Error(), "image-registry-unreachable: ")
		if !regexp.MustCompile(want).Match(log) || named != (len(logs) == 0) {
			t.Errorf("%d failures: %v, logs %q, %s", failures, err, logs, log)
		}
	}
}

// Each call of a launch's downloads gets to the telemetry of the provider.
func TestLaunchTelemetry(t *testing.T) {
	t.Parallel()

	var spec workload.WorkloadSpec

	provider := standInProvider(t, newFixtureRegistry(t), "exit 0")
	telemetry, ended := faultstest.NewTelemetry(t)
	provider.Telemetry, spec.ImageRef = telemetry, fixtureImage

	_, err := provider.Launch(t.Context(), spec)
	names := slices.Compact(slices.Sorted(slices.Values(ended())))

	if !errors.Is(err, workload.ErrStopped) ||
		!slices.Equal(names, []string{"vmimage.download", "vmimage.resolve"}) {
		t.Errorf("got the spans %v and %v", names, err)
	}
}

// wrongContent answers for every blob with bytes of the right length.
func wrongContent(writer http.ResponseWriter, r *http.Request, content []byte) bool {
	if !strings.Contains(r.URL.Path, "/blobs/") {
		return false
	}

	writer.Header().Set("Content-Length", strconv.Itoa(len(content)))
	_, _ = writer.Write(bytes.Repeat([]byte("x"), len(content)))

	return true
}

func TestSupervisorEnvironment(t *testing.T) {
	dir := t.TempDir()
	seen := filepath.Join(dir, "environment")
	provider := standInProvider(t, newFixtureRegistry(t), "/usr/bin/env >'"+seen+"'")

	t.Setenv("GITHUB_TOKEN", "registry-secret")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://person:made-up-password@127.0.0.1:1")
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "authorization=made-up-token")
	t.Setenv("HOME", dir)

	var spec workload.WorkloadSpec

	spec.ImageRef = fixtureImage

	_, err := provider.Launch(t.Context(), spec)
	if !errors.Is(err, workload.ErrStopped) {
		t.Fatalf("launch: %v", err)
	}

	//nolint:gosec // Inside the test directory.
	env, err := os.ReadFile(seen)
	if err != nil || !strings.Contains(string(env), "HOME="+dir+"\n") ||
		strings.Contains(string(env), "registry-secret") || strings.Contains(string(env), "OTEL_") {
		t.Fatalf("supervisor environment: %v\n%s", err, env)
	}
}

// Only a workload with a profile has a model in its boot record, and the log of its
// connections isn't in the folder that a deletion removes.
func TestModelRecord(t *testing.T) {
	t.Parallel()

	seen := filepath.Join(t.TempDir(), "record")
	provider := standInProvider(t, newFixtureRegistry(t), "cat >'"+seen+"'")
	provider.Link = "/run/link.sock"

	for _, profile := range []string{"", "claude-code:try"} {
		provider.Profile = profile

		var spec workload.WorkloadSpec

		spec.ImageRef, spec.Labels = fixtureImage, map[string]string{idLabel: "ID"}
		_, err := provider.Launch(t.Context(), spec)
		record, readErr := os.ReadFile(seen) //nolint:gosec // Inside the test directory.

		want := `"model":{"Profile":"claude-code:try","Socket":"/run/link.sock","Log":"` +
			provider.Folder("ID") + `.model.log"}`
		if !errors.Is(err, workload.ErrStopped) || readErr != nil ||
			strings.Contains(string(record), want) != (profile != "") ||
			strings.Contains(string(record), `"model"`) != (profile != "") {
			t.Errorf("%q: %v, %v, %s", profile, err, readErr, record)
		}
	}
}

// standInProvider replaces the supervisor with a shell script.
func standInProvider(t *testing.T, reg *fixtureRegistry, script string) Provider {
	t.Helper()

	dir := t.TempDir()
	binary := filepath.Join(dir, "supervisor")

	//nolint:gosec // A stand-in supervisor in the test directory.
	err := os.WriteFile(binary, []byte("#!/bin/sh\n"+script+"\n"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	var provider Provider

	provider.Binary, provider.Assets, provider.State = binary, reg.assets, filepath.Join(dir, "run")
	provider.Cache, provider.images = reg.cache, reg.from

	return provider
}
