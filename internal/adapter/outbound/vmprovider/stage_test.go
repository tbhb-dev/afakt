// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Share the cached archive fixture.

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"oras.land/oras-go/v2/errdef"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/faults"
	"go.tbhb.dev/afakt/internal/support/faults/faultstest"
)

// A wrong digest fails the launch before the supervisor, and so any guest,
// starts.
func TestWrongDigestStopsLaunch(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	reg.SetIntercept(wrongContent)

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

// A failed image stage is a [workload.ErrImage] that reads as its cause and still
// has it.
func TestImageStageFails(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		publish, down bool
		has           func(error) bool
	}{
		// The registry doesn't have the image.
		"missing": {false, false, func(err error) bool { return errors.Is(err, errdef.ErrNotFound) }},
		// The fetch works, but the layer is no archive, so no disk comes of it.
		"unfit": {true, false, func(err error) bool {
			return strings.HasPrefix(err.Error(), "image ubuntu@sha256:")
		}},
		"no registry": {false, true, func(err error) bool {
			fault, _ := faults.Of(err)

			return fault == faults.ImageRegistryUnreachable
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			reg := newFixtureRegistry(t)
			if test.publish {
				reg.Image(t, "test/afakt-base-ubuntu", runtime.GOARCH)
			}

			provider := standInProvider(t, reg, "exit 0")
			if test.down {
				reg.Close()
			}

			var spec workload.WorkloadSpec

			spec.ImageRef = ubuntuImage

			_, err := provider.Launch(t.Context(), spec)
			if !errors.Is(err, workload.ErrImage) || !test.has(err) ||
				strings.Contains(err.Error(), workload.ErrImage.Error()) {
				t.Fatalf("launch: %v", err)
			}
		})
	}
}

// Safety: an end of the context never counts as an image error, at whichever
// request it comes. The image always fails, so without that end, it's one.
func TestEndedContextIsNoImageError(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(draw *rapid.T) {
		reg := newFixtureRegistry(t)
		if rapid.Bool().Draw(draw, "image exists, but is unfit") {
			reg.Image(t, "test/afakt-base-ubuntu", runtime.GOARCH)
		}

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		var ending endingTransport

		ending.next, ending.end = reg.from.fetcher.Transport, cancel
		// Zero means that the context doesn't end. A launch makes fewer than 12 requests.
		ending.at = rapid.Int32Range(0, 12).Draw(draw, "ends at request")
		ending.answered = rapid.Bool().Draw(draw, "ends after the answer")

		provider := standInProvider(t, reg, "exit 0")
		provider.images.fetcher.Transport = &ending

		var spec workload.WorkloadSpec

		spec.ImageRef = ubuntuImage

		_, err := provider.Launch(ctx, spec)
		if err == nil || errors.Is(err, workload.ErrImage) != (ctx.Err() == nil) {
			draw.Fatalf("context: %v, launch: %v", ctx.Err(), err)
		}
	})
}

// endingTransport ends a context at one request, before it or after its answer.
type endingTransport struct {
	next     http.RoundTripper
	end      context.CancelFunc
	at       int32
	answered bool
	asked    atomic.Int32
}

func (e *endingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	now := e.asked.Add(1) == e.at
	if now && !e.answered {
		e.end()
	}

	response, err := e.next.RoundTrip(req)
	if now {
		e.end()
	}

	return response, errors.Join(err)
}

// A failed fetch leaves a managed workload free to launch again: it has no disk
// yet.
func TestFailedFetchManagedRetry(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	reg.SetIntercept(wrongContent)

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

	reg.SetIntercept(nil)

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

	intercept := func(writer http.ResponseWriter, request *http.Request, content []byte) bool {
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
	late.reg.SetIntercept(intercept)

	_, err := late.provider.Launch(draw.Context(), late.spec)
	late.reg.SetIntercept(nil)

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
		reg.SetIntercept(func(writer http.ResponseWriter, _ *http.Request, _ []byte) bool {
			fails := asked.Add(1) <= failures
			if fails {
				writer.WriteHeader(http.StatusServiceUnavailable)
			}

			return fails
		})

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

// Safety: whatever happens between two cleanups, a cleanup removes only logs of
// deleted workloads, the oldest first, and no more than the limit asks for. Liveness:
// when it returns, those logs count at most the limit.
func TestOldModelLogs(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(draw *rapid.T) {
		var logs modelLogs

		logs.folder, logs.state = t.TempDir(), t.TempDir()
		logs.limit = blockSize * rapid.Int64Range(0, 6).Draw(draw, "limit in blocks")

		for range rapid.IntRange(3, 8).Draw(draw, "deleted workloads") {
			logs.create(draw)
			logs.write(draw)
			logs.remove(draw)
		}

		draw.Repeat(map[string]func(*rapid.T){
			"create": logs.create, "write": logs.write, "delete": logs.remove, "clean": logs.clean,
		})
	})
}

// modelLogs is a log folder and a state folder.
type modelLogs struct {
	folder, state string
	limit         int64
	ids, seconds  int
}

func (l *modelLogs) create(draw *rapid.T) {
	l.ids++
	name := filepath.Base(new(Provider).Folder(strconv.Itoa(l.ids)))
	noError(draw, os.Mkdir(filepath.Join(l.state, name), privateDir))
}

// pick draws the folder name of a workload that exists.
func (l *modelLogs) pick(draw *rapid.T) string {
	names := namesIn(l.state)
	if len(names) == 0 {
		draw.Skip("no workload")
	}

	return rapid.SampledFrom(names).Draw(draw, "workload")
}

func (l *modelLogs) write(draw *rapid.T) {
	path := filepath.Join(l.folder, l.pick(draw)+modelLogEnd)
	l.seconds += rapid.IntRange(0, 1).Draw(draw, "seconds later")
	size := blockSize * rapid.Int64Range(0, 3).Draw(draw, "blocks")
	noError(draw, sparse(path, size, time.Unix(int64(l.seconds), 0)))
}

func (l *modelLogs) remove(draw *rapid.T) {
	noError(draw, os.Remove(filepath.Join(l.state, l.pick(draw))))
}

// onDisk returns the logs of existing workloads, and those of deleted ones, oldest
// first. Logs of the same time stay in the order of their names.
func (l *modelLogs) onDisk(draw *rapid.T) ([]string, []os.FileInfo) {
	exist, deleted := []string{}, []os.FileInfo{}

	for _, name := range namesIn(l.folder) {
		info, err := os.Stat(filepath.Join(l.folder, name))
		if err != nil {
			draw.Fatal(err)

			continue // For the nil analyzer.
		}

		_, err = os.Stat(filepath.Join(l.state, strings.TrimSuffix(name, modelLogEnd)))
		if err == nil {
			exist = append(exist, name)
		} else {
			deleted = append(deleted, info)
		}
	}

	slices.SortStableFunc(deleted, func(a, b os.FileInfo) int {
		return a.ModTime().Compare(b.ModTime())
	})

	return exist, deleted
}

func (l *modelLogs) clean(draw *rapid.T) {
	exist, deleted := l.onDisk(draw)
	folder, folderErr := os.OpenRoot(l.folder)
	workloads, stateErr := os.OpenRoot(l.state)
	noError(draw, folderErr, stateErr)

	defer func() { _, _ = folder.Close(), workloads.Close() }()

	old, err := oldModelLogs(folder, workloads, l.limit)
	noError(draw, err)

	if len(old) > len(deleted) || !slices.Equal(infoNames(old), infoNames(deleted[:len(old)])) {
		draw.Fatalf("chose %v of %v", infoNames(old), infoNames(deleted))
	}

	var kept int64
	for _, info := range deleted[len(old):] {
		kept += max(info.Size(), blockSize)
	}

	if kept > l.limit ||
		len(old) > 0 && kept+max(deleted[len(old)-1].Size(), blockSize) <= l.limit {
		draw.Fatalf("%d bytes stay with a limit of %d", kept, l.limit)
	}

	noError(draw, cleanModelLogs(l.folder, l.state, l.limit))

	want := slices.Sorted(slices.Values(append(exist, infoNames(deleted[len(old):])...)))
	if got := namesIn(l.folder); !slices.Equal(got, want) {
		draw.Fatalf("got %v, want %v", got, want)
	}
}

// Safety: a cleanup removes nothing but the logs of connections, and without the state
// folder, it removes none of them.
func TestCleanModelLogsLeavesOthers(t *testing.T) {
	t.Parallel()

	logs, state := t.TempDir(), t.TempDir()
	name := func(id string) string { return filepath.Base(new(Provider).Folder(id)) }
	err := errors.Join(
		os.Symlink("target", filepath.Join(logs, name("link")+modelLogEnd)),
		os.Mkdir(filepath.Join(logs, name("folder")+modelLogEnd), privateDir),
	)

	for _, file := range []string{
		"target", "worker.out.log", name("failed") + failedEnd, name("own") + ".log", "ID.model.log",
	} {
		err = errors.Join(err, os.WriteFile(filepath.Join(logs, file), nil, privateFile))
	}

	want, gone := namesIn(logs), name("gone")+modelLogEnd

	err = errors.Join(err, os.WriteFile(filepath.Join(logs, gone), nil, privateFile))
	if err != nil {
		t.Fatal(err)
	}

	err = cleanModelLogs(logs, filepath.Join(state, "missing"), 0)
	if !errors.Is(err, os.ErrNotExist) || !slices.Contains(namesIn(logs), gone) {
		t.Fatalf("without the state folder: %v, %v", err, namesIn(logs))
	}

	err = cleanModelLogs(logs, state, 0)
	if err != nil || !slices.Equal(namesIn(logs), want) {
		t.Fatalf("got %v, want %v: %v", namesIn(logs), want, err)
	}
}

// Safety: a failed lookup leaves the logs in place and reports why.
func TestCleanModelLogsCannotCheckWorkload(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root can search the state folder")
	}

	logs, state := t.TempDir(), t.TempDir()

	var provider Provider

	provider.Logs, provider.State = logs, state
	log := provider.modelLog(provider.Folder("gone"))
	err := errors.Join(
		os.WriteFile(log, nil, privateFile),
		os.Chmod(state, 0o400),
	)

	//nolint:gosec // Restore the private folder after the test.
	t.Cleanup(func() { _ = os.Chmod(state, privateDir) })

	if err != nil {
		t.Fatal(err)
	}

	err = cleanModelLogs(logs, state, 0)
	_, statErr := os.Stat(log)

	if !errors.Is(err, os.ErrPermission) || statErr != nil {
		t.Fatalf("cleanup: %v, log: %v", err, statErr)
	}
}

// Safety: a workload that starts while cleanups run keeps its log. A log that another
// cleanup removed first is no error.
func TestCleanModelLogsBesideOthers(t *testing.T) {
	t.Parallel()

	logs, state := t.TempDir(), t.TempDir()
	ended := make(chan error, 2)

	var launched atomic.Bool

	for range cap(ended) {
		go func() {
			var err error
			for err == nil && !launched.Load() {
				err = cleanModelLogs(logs, state, 0)
			}

			ended <- err
		}()
	}

	var err error

	// Each workload starts as a launch does, folder first. Every second one is deleted.
	for number := range 400 {
		name := filepath.Base(new(Provider).Folder(strconv.Itoa(number)))
		folder := filepath.Join(state, name)
		err = errors.Join(err, os.Mkdir(folder, privateDir),
			os.WriteFile(filepath.Join(logs, name+modelLogEnd), nil, privateFile))

		if number%2 == 0 {
			err = errors.Join(err, os.Remove(folder))
		}
	}

	launched.Store(true)

	err = errors.Join(err, <-ended, <-ended, cleanModelLogs(logs, state, 0))
	if err != nil || len(namesIn(logs)) != 200 {
		t.Fatalf("%d logs stayed, want 200: %v", len(namesIn(logs)), err)
	}
}

// Safety: a launch with a profile removes only the oldest logs of deleted workloads.
func TestLaunchCleansModelLogs(t *testing.T) {
	t.Parallel()

	provider, spec := modelLogLaunch(t, "exit 0")
	logs := bigModelLogs(t, provider, "exists", "1", "2", "3", "4")

	// The two newest logs fit exactly. One more would fit with a 1 GiB limit.
	err := errors.Join(os.MkdirAll(provider.Folder("exists"), privateDir),
		sparse(logs[2], 1, time.Unix(0, 0).Add(2*time.Hour)))
	if err != nil {
		t.Fatal(err)
	}

	_, err = provider.Launch(t.Context(), spec)
	want := slices.Sorted(slices.Values([]string{logs[0], logs[3], logs[4]}))
	got, globErr := filepath.Glob(filepath.Join(provider.Logs, "*"+modelLogEnd))

	if !errors.Is(err, workload.ErrStopped) || globErr != nil || !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v: %v, %v", got, want, err, globErr)
	}
}

// Liveness: a failed cleanup warns and the supervisor still starts.
//
//nolint:paralleltest // It replaces the program's log.
func TestLaunchWarnsIfModelLogsCannotBeRemoved(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root removes files from a read-only folder")
	}

	var warnings bytes.Buffer

	previous := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&warnings, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	started := filepath.Join(t.TempDir(), "started")
	provider, spec := modelLogLaunch(t, "touch '"+started+"'")
	spec.Labels = map[string]string{idLabel: "new"}
	logs := bigModelLogs(t, provider, "1", "2", "3")

	// The folder lets the launch write the supervisor's log, but remove nothing.
	err := errors.Join(
		os.WriteFile(provider.supervisorLog(provider.Folder("new")), nil, privateFile),
		os.Chmod(provider.Logs, 0o500), //nolint:gosec // A folder, read-only.
	)

	//nolint:gosec // A folder, which only its owner can open again.
	t.Cleanup(func() { _ = os.Chmod(provider.Logs, privateDir) })

	if err != nil {
		t.Fatal(err)
	}

	_, err = provider.Launch(t.Context(), spec)
	_, statErr := os.Stat(started)
	left, _ := filepath.Glob(filepath.Join(provider.Logs, "*"+modelLogEnd))

	slices.Sort(logs)

	if !errors.Is(err, workload.ErrStopped) || statErr != nil || !slices.Equal(left, logs) {
		t.Fatalf("launch: %v, %v, logs %v", err, statErr, left)
	}

	if !strings.Contains(warnings.String(), `level=WARN msg="connection logs not cleaned"`) {
		t.Fatalf("missing cleanup warning: %s", &warnings)
	}
}

// modelLogLaunch is a launch with a profile whose logs have a folder of their own.
func modelLogLaunch(t *testing.T, script string) (Provider, workload.WorkloadSpec) {
	t.Helper()

	provider := standInProvider(t, newFixtureRegistry(t), script)
	provider.Logs, provider.Profile = t.TempDir(), "claude-code:try"

	var spec workload.WorkloadSpec

	spec.ImageRef = fixtureImage

	return provider, spec
}

// bigModelLogs makes a sparse log of 500 MB for each workload, each an hour newer than
// the one before, and returns their paths.
func bigModelLogs(t *testing.T, provider Provider, workloadIDs ...string) []string {
	t.Helper()

	paths := make([]string, len(workloadIDs))

	for hour, workloadID := range workloadIDs {
		paths[hour] = provider.modelLog(provider.Folder(workloadID))

		err := sparse(paths[hour], 500_000_000, time.Unix(0, 0).Add(time.Duration(hour)*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
	}

	return paths
}

// sparse makes a file of this size, last written at this time, without any content.
func sparse(path string, size int64, at time.Time) error {
	return errors.Join(os.WriteFile(path, nil, privateFile),
		os.Truncate(path, size), os.Chtimes(path, at, at))
}

// namesIn lists a folder, sorted. A folder that can't be read is empty.
func namesIn(dir string) []string {
	entries, _ := os.ReadDir(dir)
	names := make([]string, len(entries))

	for index, entry := range entries {
		names[index] = entry.Name()
	}

	return names
}

func infoNames(infos []os.FileInfo) []string {
	names := make([]string, len(infos))
	for index, info := range infos {
		names[index] = info.Name()
	}

	return names
}

func noError(draw *rapid.T, errs ...error) {
	err := errors.Join(errs...)
	if err != nil {
		draw.Fatal(err)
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
