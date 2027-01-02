// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise private supervisor state.

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

func TestSupervisorLog(t *testing.T) {
	t.Parallel()

	var handle guest

	handle.dir = t.TempDir()
	handle.logPath = filepath.Join(handle.dir, "supervisor.log")

	for _, message := range []string{"first\n", "second\n"} {
		log, err := handle.openSupervisorLog()
		if err != nil {
			t.Fatal(err)
		}

		_, err = log.WriteString(message)
		closeErr := log.Close()

		if err != nil || closeErr != nil {
			t.Fatal(errors.Join(err, closeErr))
		}
	}

	path := filepath.Join(handle.dir, "supervisor.log")
	//nolint:gosec // The path is inside the test temporary directory.
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "first\nsecond\n" {
		t.Fatalf("supervisor log: %q, %v", data, err)
	}

	info, err := os.Stat(path)
	if err != nil || info == nil || info.Mode().Perm() != privateFile {
		t.Fatalf("log permissions: %v, %v", info, err)
	}
}

func TestSupervisorLogRefusesSymlink(t *testing.T) {
	t.Parallel()

	var handle guest

	handle.dir = t.TempDir()
	handle.logPath = filepath.Join(handle.dir, "supervisor.log")
	target := filepath.Join(t.TempDir(), "target")

	err := os.WriteFile(target, nil, privateFile)
	if err != nil {
		t.Fatal(err)
	}

	err = os.Symlink(target, filepath.Join(handle.dir, "supervisor.log"))
	if err != nil {
		t.Fatal(err)
	}

	log, err := handle.openSupervisorLog()
	if log != nil {
		_ = log.Close()
	}

	if err == nil {
		t.Fatal("expected symlink refusal")
	}
}

func TestRestoreControlSocket(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Keep the test path short under Bazel.

	var plan boot

	plan.Socket = t.TempDir() + "/.state/afakt/run/id/control"
	plan.Key = make([]byte, control.KeySize)

	stop, err := plan.listen(func(conn net.Conn, op byte) { _, _ = conn.Write([]byte{op}) })
	if err != nil {
		t.Fatal(err)
	}

	defer stop()

	info, err := os.Stat(filepath.Join(filepath.Dir(plan.Socket), "..", ".."))
	if err != nil || info.Mode().Perm() != privateDir {
		t.Fatalf("fresh state parent: %v, %v", info, err)
	}

	err = os.RemoveAll(filepath.Dir(plan.Socket))
	if err != nil {
		t.Fatal(err)
	}

	var handle guest

	handle.socket, handle.key = plan.Socket, plan.Key

	ctx, cancel := context.WithTimeout(t.Context(), stopLimit)
	defer cancel()

	conn, err := handle.askStop(ctx, 'K')
	if err != nil || conn == nil {
		t.Fatal(err)

		return
	}

	_ = conn.Close()
}

// untouched wants no virtual machine asked for, and no folder of a workload.
func untouched(t *testing.T, provider Provider) {
	t.Helper()

	_, state := os.Stat(provider.State)
	_, started := os.Stat(filepath.Join(filepath.Dir(provider.State), "started"))

	if !errors.Is(state, os.ErrNotExist) || !errors.Is(started, os.ErrNotExist) {
		t.Errorf("a workload's folder: %v, a supervisor: %v", state, started)
	}
}

// preparing is a preparation without a launch, on a computer whose supervisor would leave
// a mark if anything started it.
type preparing struct {
	*fixtureRegistry

	provider Provider
	want     boot
}

func newPreparing(t *testing.T) preparing {
	t.Helper()

	reg := newFixtureRegistry(t)
	provider := standInProvider(t, reg, `touch "$(dirname "$0")/started"`)

	return preparing{reg, provider, reg.plan()}
}

// publishBase makes the base image Alpine one that a disk can be made of.
func (setup preparing) publishBase(t *testing.T) {
	t.Helper()

	setup.publishAgents(t, "base")
	setup.Tag("test/afakt-base-alpine", latestTag, setup.Tagged(agents, latestTag))
}

func (setup preparing) prepare(ctx context.Context, t *testing.T) error {
	t.Helper()

	return setup.want.prepare(ctx, t.TempDir(), setup.provider.imageSource(), nil)
}

// checkContent wants the file at path to have the content that its name says.
func checkContent(t *testing.T, path string) {
	t.Helper()

	name := filepath.Base(path)

	data, err := fs.ReadFile(os.DirFS(filepath.Dir(path)), name)
	if fmt.Sprintf("%x", sha256.Sum256(data)) != name {
		t.Errorf("%s doesn't have the content of its name: %v", path, err)
	}
}

// checkFree wants nobody to hold the lock at path.
func checkFree(path string) error {
	lock, err := files.TryLock(path, files.Exclusive)
	if err != nil || lock == nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	return lock.Unlock()
}

// checkCache wants every part in the cache to have the content of its name, no lock of the
// cache held, and as many image disks as disks says.
func checkCache(t *testing.T, cache string, disks int) {
	t.Helper()

	found := 0

	err := filepath.WalkDir(cache, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		name, folder := entry.Name(), filepath.Base(filepath.Dir(path))

		switch {
		case name == "lock" || strings.HasSuffix(name, ".lock"):
			return checkFree(path)
		case folder == "images":
			found++
		case folder == "blobs":
			checkContent(t, path)
		}

		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) || found != disks {
		t.Errorf("cache: %v, %d image disks, want %d", err, found, disks)
	}
}

// Safety: a preparation refuses content that doesn't match its digest. It keeps none of
// it, records no use of the cache, and the next one goes through.
func TestPrepareWrongDigest(t *testing.T) {
	t.Parallel()

	setup := newPreparing(t)
	setup.publishBase(t)
	setup.SetIntercept(wrongContent)

	err := setup.prepare(t.Context(), t)
	if !errors.Is(err, workload.ErrImage) ||
		!strings.Contains(fmt.Sprint(err), "doesn't match its digest") {
		t.Fatalf("prepared wrong content: %v", err)
	}

	checkCache(t, setup.cache, 0)
	untouched(t, setup.provider)
}

// Safety and liveness: a worker's preparation takes the private image from the cache,
// without a request to the server or the registry, and records nothing of a workload.
func TestPreparePrivateFromCache(t *testing.T) {
	t.Parallel()

	setup := newPreparing(t)
	index, manifest := setup.publishAgents(t, "signed")

	_, err := setup.serverFills(t, setup.cache)(t.Context(), index)
	if err != nil {
		t.Fatal(err)
	}

	setup.want.Spec.ImageRef = workload.PrivateImage + "@" + index
	setup.want.Client = &Client{Remove: true, Worker: "atelier"}

	// The built-in VM image comes from the registry once.
	err = setup.prepare(t.Context(), t)
	if err != nil {
		t.Fatal(err)
	}

	before := len(setup.Downloads())

	setup.SetIntercept(func(writer http.ResponseWriter, request *http.Request, _ []byte) bool {
		t.Errorf("asked the registry: %s", request.URL.Path)
		writer.WriteHeader(http.StatusServiceUnavailable)

		return true
	})

	err = setup.prepare(t.Context(), t)
	if err != nil || len(setup.Downloads()) != before {
		t.Fatalf("from the cache: %v, downloads %v", err, setup.Downloads())
	}

	checkCache(t, setup.cache, 1)
	untouched(t, setup.provider)

	_, err = os.Stat(filepath.Join(setup.cache, cachedBlob(manifest)))
	records, listed := os.ReadDir(filepath.Join(setup.cache, "workload-folders"))

	if errors.Join(err, listed) != nil || len(records) != 0 {
		t.Errorf("the manifest: %v, records of workloads: %v, %v", err, records, listed)
	}
}

// Safety and liveness: a preparation that's canceled before, during, or after the
// download leaves no half part under its name, no lock and no workload, and the next one
// goes through.
func TestPrepareCanceled(t *testing.T) {
	t.Parallel()

	for _, when := range []string{"before", "during", "after"} {
		t.Run(when, func(t *testing.T) {
			t.Parallel()

			setup := newPreparing(t)
			setup.publishBase(t)

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			dir := t.TempDir()
			release := cancelWhen(ctx, t, setup, when, dir, cancel)

			err := setup.want.prepare(ctx, dir, setup.provider.imageSource(), nil)
			if !errors.Is(err, context.Canceled) || errors.Is(err, workload.ErrImage) {
				t.Fatalf("got %v", err)
			}

			release()
			checkCache(t, setup.cache, 0)
			untouched(t, setup.provider)

			setup.SetIntercept(nil)

			err = setup.prepare(t.Context(), t)
			if err != nil {
				t.Fatalf("the next try: %v", err)
			}

			checkCache(t, setup.cache, 1)
		})
	}
}

// cancelWhen arranges for cancel to end a preparation into dir before, during, or after
// its downloads. It returns what undoes the arrangement.
func cancelWhen(
	ctx context.Context, t *testing.T, setup preparing, when, dir string, cancel context.CancelFunc,
) func() {
	t.Helper()

	switch when {
	case "before":
		cancel()
	case "during": // Half of each part arrives, and then nothing.
		setup.SetIntercept(func(
			writer http.ResponseWriter, request *http.Request, content []byte,
		) bool {
			if !strings.Contains(request.URL.Path, "/blobs/") {
				return false
			}

			writer.Header().Set("Content-Length", strconv.Itoa(len(content)))
			_, _ = writer.Write(content[:len(content)/2])
			_ = http.NewResponseController(writer).Flush()

			cancel()
			<-request.Context().Done()

			return true
		})
	default: // Another run makes the image's disk, so this one waits after its downloads.
		name := filepath.Join(setup.cache, "images", "lock")

		err := errors.Join(os.MkdirAll(filepath.Dir(name), privateDir), atomicfile.Create(name))
		if err != nil {
			t.Fatal(err)
		}

		lock, err := files.TryLock(name, files.Exclusive)
		if err != nil || lock == nil {
			t.Fatal(err)

			return nil // For the nil analyzer.
		}

		go func() {
			// The boot folder has its name once every download is there.
			for _, err := os.Stat(filepath.Join(dir, bootDir)); err != nil && ctx.Err() == nil; {
				time.Sleep(retryDelay)

				_, err = os.Stat(filepath.Join(dir, bootDir))
			}

			cancel()
		}()

		return func() { _ = lock.Unlock() }
	}

	return func() {}
}
