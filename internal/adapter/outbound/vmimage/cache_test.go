// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmimage_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
)

const content = "the content of a layer"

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
		if err != nil || len(kept) != 0 {
			t.Fatalf("kept %v: %v", kept, err)
		}
	}
}

// A link or a pipe in place of an entry is replaced by a fetch.
func TestNotAFile(t *testing.T) {
	t.Parallel()

	outside := write(t, vmimage.Cache{Dir: t.TempDir()}, "outside", content)

	for kind, replace := range map[string]func(string) error{
		"link": func(entry string) error { return os.Symlink(outside, entry) },
		"pipe": func(entry string) error { return syscall.Mkfifo(entry, 0o600) },
	} {
		var calls atomic.Int32

		cache := vmimage.Cache{Dir: t.TempDir()}
		entry := write(t, cache, "blobs", "")

		err := errors.Join(os.Remove(entry), replace(entry))
		if err == nil {
			err = place(t.Context(), t, cache, serve(content, &calls))
		}

		if err != nil || calls.Load() != 1 {
			t.Fatalf("%s: %d fetches: %v", kind, calls.Load(), err)
		}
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

	if !errors.Is(err, context.DeadlineExceeded) || calls.Load() != 0 || <-first != nil {
		t.Fatalf("waiting caller: %v", err)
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
