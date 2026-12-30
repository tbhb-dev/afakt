// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmimage"
)

const (
	content = "the content of a layer"
	link    = "link"
)

func blob() vmimage.Blob {
	var want vmimage.Blob

	want.Digest = fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(content)))
	want.Size = int64(len(content))

	return want
}

// serve sends data from any offset and counts the calls.
func serve(data string, calls *atomic.Int32) vmimage.Source {
	return func(_ context.Context, offset int64) (io.ReadCloser, int64, error) {
		calls.Add(1)
		time.Sleep(lockHold)

		return io.NopCloser(strings.NewReader(data[offset:])), offset, nil
	}
}

const lockHold = 200 * time.Millisecond

func place(ctx context.Context, t *testing.T, cache vmimage.Cache, source vmimage.Source) error {
	t.Helper()

	dest := filepath.Join(t.TempDir(), "blob")

	err := cache.Place(ctx, blob(), dest, source)
	if err != nil {
		return fmt.Errorf("place: %w", err)
	}

	got, err := os.ReadFile(dest) //nolint:gosec // Inside the test directory.
	if err != nil || string(got) != content {
		t.Fatalf("placed %q: %v", got, err)
	}

	return nil
}

func write(t *testing.T, cache vmimage.Cache, folder, data string) string {
	t.Helper()

	path := filepath.Join(cache.Dir, folder, strings.TrimPrefix(blob().Digest, "sha256:"))

	err := os.MkdirAll(filepath.Dir(path), 0o700)
	if err == nil {
		err = os.WriteFile(path, []byte(data), 0o600)
	}

	if err != nil {
		t.Fatal(err)
	}

	return path
}

// Callers at once fetch a blob once, and later callers not at all.
func TestOneFetch(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	cache := vmimage.Cache{Dir: t.TempDir()}
	results := make(chan error)

	for range 2 {
		go func() { results <- place(t.Context(), t, cache, serve(content, &calls)) }()
	}

	err := errors.Join(<-results, <-results, place(t.Context(), t, cache, serve(content, &calls)))
	if err != nil || calls.Load() != 1 {
		t.Fatalf("%d fetches: %v", calls.Load(), err)
	}
}

// Damaged content in the cache is fetched again.
func TestDamaged(t *testing.T) {
	t.Parallel()

	for folder, data := range map[string]string{
		"blobs":   "damaged",
		"partial": "damaged bytes",
	} {
		var calls atomic.Int32

		cache := vmimage.Cache{Dir: t.TempDir()}
		write(t, cache, folder, data)

		err := place(t.Context(), t, cache, serve(content, &calls))
		if err != nil {
			t.Fatalf("%s: %v", folder, err)
		}
	}
}

func TestDamagedReadOnlyPartial(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	cache := vmimage.Cache{Dir: t.TempDir()}
	partial := write(t, cache, "partial", strings.ToUpper(content))

	err := os.Chmod(partial, 0o400)
	if err != nil {
		t.Fatal(err)
	}

	err = place(t.Context(), t, cache, serve(content, &calls))
	if err != nil || calls.Load() != 1 {
		t.Fatalf("%d fetches: %v", calls.Load(), err)
	}
}

func TestReplaceEntryWithOpenReader(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	const damaged = "damaged"

	cache := vmimage.Cache{Dir: t.TempDir()}
	entry := write(t, cache, "blobs", damaged)

	err := os.Chmod(entry, 0o400)
	if err != nil {
		t.Fatal(err)
	}

	reader, err := os.Open(filepath.Clean(entry))
	if err != nil {
		t.Fatal(err)
	}

	source := serve(content, &calls)
	first := place(t.Context(), t, cache, source)

	data, err := io.ReadAll(reader)
	err = errors.Join(err, reader.Close())

	if err != nil || string(data) != damaged {
		t.Fatalf("reader holds %q: %v", data, err)
	}

	if first != nil {
		t.Logf("replacement waited for the reader to close: %v", first)
	}

	err = place(t.Context(), t, cache, source)
	if err != nil || calls.Load() != 1 {
		t.Fatalf("%d fetches: %v", calls.Load(), err)
	}

	holdsContent(t, entry)
}

func TestPublishRetry(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	cache := vmimage.Cache{Dir: t.TempDir()}
	entry := filepath.Join(cache.Dir, "blobs", strings.TrimPrefix(blob().Digest, "sha256:"))
	source := serve(content, &calls)

	err := os.MkdirAll(filepath.Join(entry, "child"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	err = place(t.Context(), t, cache, source)
	if err == nil || calls.Load() != 1 {
		t.Fatalf("first attempt: %d fetches, %v", calls.Load(), err)
	}

	err = os.RemoveAll(entry)
	if err == nil {
		err = place(t.Context(), t, cache, source)
	}

	if err != nil || calls.Load() != 1 {
		t.Fatalf("%d fetches: %v", calls.Load(), err)
	}
}

func TestWrongContent(t *testing.T) {
	t.Parallel()

	for _, data := range []string{strings.ToUpper(content), content + "more"} {
		var calls atomic.Int32

		cache := vmimage.Cache{Dir: t.TempDir()}

		err := place(t.Context(), t, cache, serve(data, &calls))
		if !errors.Is(err, vmimage.ErrMismatch) {
			t.Fatalf("accepted %q: %v", data, err)
		}

		kept, err := filepath.Glob(filepath.Join(cache.Dir, "*", "*"))
		if err != nil {
			t.Fatal(err)
		}

		for _, path := range kept {
			if !strings.HasSuffix(path, ".lock") {
				t.Errorf("kept %s after rejecting content", path)
			}
		}
	}
}

func replaceFile(t *testing.T, path, kind, outside string) {
	t.Helper()

	err := os.Remove(path)
	if err != nil {
		t.Fatal(err)
	}

	if kind == link {
		err = os.Symlink(outside, path)
		if err != nil {
			t.Skipf("symlink: %v", err)
		}

		return
	}

	err = os.Mkdir(path, 0o700)
	if err != nil {
		t.Fatal(err)
	}
}

// A link or an empty folder in place of an entry is replaced by a fetch.
func TestNotAFile(t *testing.T) {
	t.Parallel()

	outside := write(t, vmimage.Cache{Dir: t.TempDir()}, "outside", content)

	for _, kind := range []string{link, "folder"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()

			var calls atomic.Int32

			cache := vmimage.Cache{Dir: t.TempDir()}
			replaceFile(t, write(t, cache, "blobs", ""), kind, outside)

			err := place(t.Context(), t, cache, serve(content, &calls))
			if err != nil || calls.Load() != 1 {
				t.Fatalf("%d fetches: %v", calls.Load(), err)
			}
		})
	}
}

// A transfer that stops halfway resumes where it stopped.
func TestResume(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	cache := vmimage.Cache{Dir: t.TempDir()}
	half := len(content) / 2

	err := place(t.Context(), t, cache, serve(content[:half], &calls))
	if !errors.Is(err, vmimage.ErrShort) {
		t.Fatalf("half: %v", err)
	}

	var asked int64

	err = place(
		t.Context(),
		t,
		cache,
		func(ctx context.Context, offset int64) (io.ReadCloser, int64, error) {
			asked = offset

			return serve(content, &calls)(ctx, offset)
		},
	)
	if err != nil || asked != int64(half) {
		t.Fatalf("resumed at %d: %v", asked, err)
	}
}

// A caller that waits for another one stops with its context.
func TestWaitEnds(t *testing.T) {
	t.Parallel()

	cache := vmimage.Cache{Dir: t.TempDir()}
	started, release := make(chan struct{}), make(chan struct{})
	first := make(chan error)

	go func() {
		first <- place(t.Context(), t, cache, func(context.Context, int64) (io.ReadCloser, int64, error) {
			close(started)
			<-release

			return io.NopCloser(strings.NewReader(content)), 0, nil
		})
	}()

	<-started

	ctx, cancel := context.WithTimeout(t.Context(), lockHold)
	defer cancel()

	var calls atomic.Int32

	err := place(ctx, t, cache, serve(content, &calls))

	close(release)

	firstErr := <-first
	if !errors.Is(err, context.DeadlineExceeded) || calls.Load() != 0 || firstErr != nil {
		t.Fatalf("waiting caller: %v, first caller: %v", err, firstErr)
	}
}

func holdsContent(t *testing.T, paths ...string) {
	t.Helper()

	for _, path := range paths {
		got, err := os.ReadFile(path) //nolint:gosec // Inside the test directories.
		if err != nil || string(got) != content {
			t.Fatalf("%s holds %q: %v", path, got, err)
		}
	}
}

// A write to one caller's file changes neither the entry nor another one's.
func TestOwnFile(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	cache := vmimage.Cache{Dir: t.TempDir()}
	folder := t.TempDir()
	first, second := filepath.Join(folder, "first"), filepath.Join(folder, "second")
	entry := filepath.Join(cache.Dir, "blobs", strings.TrimPrefix(blob().Digest, "sha256:"))

	err := errors.Join(
		cache.Place(t.Context(), blob(), first, serve(content, &calls)),
		cache.Place(t.Context(), blob(), second, serve(content, &calls)),
	)
	if err == nil {
		err = os.WriteFile(first, []byte("written by a workload"), 0o600)
	}

	if err != nil {
		t.Fatal(err)
	}

	holdsContent(t, entry, second)

	info, err := os.Stat(entry)
	if err != nil || info.Mode().Perm()&0o622 != 0o400 {
		t.Fatalf("entry mode: %v %v", info, err)
	}

	left, err := os.ReadDir(folder)
	if err != nil || len(left) != 2 || calls.Load() != 1 {
		t.Fatalf("%d fetches, left %v: %v", calls.Load(), left, err)
	}
}

// The caller's old file stays when there's no new one.
func TestKeepsOld(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	dest := write(t, vmimage.Cache{Dir: t.TempDir()}, "caller", "old")
	cache := vmimage.Cache{Dir: t.TempDir()}

	err := cache.Place(t.Context(), blob(), dest, serve(strings.ToUpper(content), &calls))

	got, readErr := os.ReadFile(dest) //nolint:gosec // Inside the test directory.
	if !errors.Is(err, vmimage.ErrMismatch) || readErr != nil || string(got) != "old" {
		t.Fatalf("holds %q: %v, %v", got, err, readErr)
	}
}

// An ended context stops the check of an entry, without a fetch.
func TestCanceled(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	cache := vmimage.Cache{Dir: t.TempDir()}
	write(t, cache, "blobs", content)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := place(ctx, t, cache, serve(content, &calls))
	if !errors.Is(err, context.Canceled) || calls.Load() != 0 {
		t.Fatalf("%d fetches: %v", calls.Load(), err)
	}
}

// A context that ends during a transfer stops it, even when the source goes on.
func TestCanceledTransfer(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	source := func(context.Context, int64) (io.ReadCloser, int64, error) {
		cancel()

		return io.NopCloser(strings.NewReader(content)), 0, nil
	}

	err := place(ctx, t, vmimage.Cache{Dir: t.TempDir()}, source)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// A waiting caller takes over when the one that fetches is canceled.
func TestTakeOver(t *testing.T) {
	t.Parallel()

	cache := vmimage.Cache{Dir: t.TempDir()}
	half := len(content) / 2
	started := make(chan struct{})
	first, second := make(chan error), make(chan error)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	go func() {
		first <- place(ctx, t, cache, func(ctx context.Context, _ int64) (io.ReadCloser, int64, error) {
			reader, writer := io.Pipe()

			go func() {
				_, _ = io.WriteString(writer, content[:half])

				close(started)
				<-ctx.Done()
				writer.CloseWithError(ctx.Err())
			}()

			return reader, 0, nil
		})
	}()

	<-started

	var asked atomic.Int64

	go func() {
		var calls atomic.Int32

		second <- place(t.Context(), t, cache,
			func(ctx context.Context, offset int64) (io.ReadCloser, int64, error) {
				asked.Store(offset)

				return serve(content, &calls)(ctx, offset)
			})
	}()

	// Let the second caller reach the lock.
	time.Sleep(lockHold)
	cancel()

	firstErr, secondErr := <-first, <-second
	if !errors.Is(firstErr, context.Canceled) || secondErr != nil || asked.Load() != int64(half) {
		t.Fatalf("first %v, second %v at %d", firstErr, secondErr, asked.Load())
	}
}

// A link or a folder in place of the partial file is refused and left alone.
func TestPartialNotAFile(t *testing.T) {
	t.Parallel()

	outside := write(t, vmimage.Cache{Dir: t.TempDir()}, "outside", "outside")

	for _, kind := range []string{link, "folder"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()

			var calls atomic.Int32

			cache := vmimage.Cache{Dir: t.TempDir()}
			partial := write(t, cache, "partial", "")
			replaceFile(t, partial, kind, outside)

			err := place(t.Context(), t, cache, serve(content, &calls))

			_, statErr := os.Lstat(partial)
			got, readErr := os.ReadFile(outside) //nolint:gosec // Inside the test directory.

			failure := errors.Join(statErr, readErr)
			if err == nil || calls.Load() != 0 || failure != nil || string(got) != "outside" {
				t.Fatalf("%d fetches, outside %q: %v", calls.Load(), got, errors.Join(err, failure))
			}
		})
	}
}

func TestNoFolder(t *testing.T) {
	t.Parallel()

	var (
		cache vmimage.Cache
		calls atomic.Int32
	)

	err := place(t.Context(), t, cache, serve(content, &calls))
	if err == nil || calls.Load() != 0 {
		t.Fatalf("%d fetches: %v", calls.Load(), err)
	}
}

// A digest never becomes a path before it's checked.
func TestInvalidDigest(t *testing.T) {
	t.Parallel()

	var bad vmimage.Blob

	bad.Digest = "sha256:../../escape"

	err := vmimage.Cache{Dir: t.TempDir()}.Place(t.Context(), bad, "unused", nil)
	if err == nil {
		t.Fatal("accepted")
	}
}

// A cache-only fetch sends no request. It succeeds only by a digest, without a check
// of signatures, and with each part that the digest leads to whole. A disk that fails
// and an ended context keep their own errors.
func TestImageCacheOnly(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(draw *rapid.T) {
		fix := newImageFixture(t)
		index := fix.registry.Tagged(imageRepo, "latest").Digest
		err := fix.image(t.Context(), t)

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		const byTag = ":latest"

		byIndex := "@" + index.String()
		asked := rapid.SampledFrom([]string{byIndex, "@" + fix.manifest.Digest.String(), byTag}).
			Draw(draw, "asked")
		fix.reference = fix.registry.Host() + "/" + imageRepo + asked
		fix.fetcher.CacheOnly = true
		fix.registry.Close() // A request would fail, with another error than these.

		// Root can read a file of any mode. Windows has no effective UID
		// (Geteuid returns -1), and chmod doesn't remove read access there.
		denied := map[bool]error{false: fs.ErrPermission}[os.Geteuid() <= 0]
		harms := map[string]struct {
			do   func(string) error
			want error
		}{
			"none": {func(string) error { return nil }, nil},
			"gone": {os.Remove, vmimage.ErrNotCached},
			"emptied": {func(p string) error {
				return errors.Join(os.Chmod(p, 0o600), os.WriteFile(p, nil, 0o600))
			}, vmimage.ErrNotCached},
			"unreadable": {func(p string) error { return os.Chmod(p, 0) }, denied},
			"verified": {func(string) error {
				fix.checked(nil)

				return nil
			}, vmimage.ErrNotCached},
		}
		// The folder of partial downloads only keeps lock files.
		parts, globErr := filepath.Glob(filepath.Join(fix.fetcher.Cache, "blobs", "*"))
		part := rapid.SampledFrom(parts).Draw(draw, "part")
		harm := rapid.SampledFrom(slices.Sorted(maps.Keys(harms))).Draw(draw, "harm")
		err = errors.Join(err, globErr, harms[harm].do(part))

		want := harms[harm].want
		if asked != byIndex && filepath.Base(part) == index.Encoded() {
			want = nil // The manifest doesn't lead to the index.
		}

		if asked == byTag || harm == "verified" {
			want = vmimage.ErrNotCached
		}

		// A tag never comes from the cache, so only a digest notices the end.
		if rapid.Bool().Draw(draw, "canceled") && asked != byTag {
			cancel()

			want = context.Canceled
		}

		got := fix.image(ctx, t)
		if err != nil || !errors.Is(got, want) {
			draw.Fatalf("%s, %s %s: %v, want %v (%v)", asked, harm, part, got, want, err)
		}
	})
}
