// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agentstore_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/agentstore"
	"go.tbhb.dev/afakt/internal/domain/agentrun"
)

func readTranscript(store *agentstore.Store, runID string, offset int64) ([]byte, error) {
	reader, err := store.OpenTranscript(runID, offset)
	if err != nil {
		return nil, fmt.Errorf("open transcript: %w", err)
	}

	data, err := io.ReadAll(reader)

	return data, errors.Join(err, reader.Close())
}

func TestStoreTranscript(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		const runID = "run1"

		folder := t.TempDir()
		store := agentstore.New(folder)

		err := store.SaveLaunch(sampleLaunch(runID, time.Now().UTC()))
		if err != nil {
			run.Fatal(err)
		}

		var want []byte

		checkTranscript(run, store, runID, want)

		parts := rapid.SliceOfN(rapid.SliceOfN(rapid.Byte(), 0, 128), 1, 12).Draw(run, "parts")
		for _, part := range parts {
			err := store.AppendTranscript(runID, part)
			if err != nil {
				run.Fatal(err)
			}

			want = append(want, part...)
			store = agentstore.New(folder)

			checkTranscript(run, store, runID, want)
		}
	})
}

func checkTranscript(run *rapid.T, store *agentstore.Store, runID string, want []byte) {
	run.Helper()

	size, err := store.TranscriptSize(runID)
	if err != nil || size != int64(len(want)) {
		run.Fatalf("size = %d, %v; want %d", size, err, len(want))
	}

	offset := rapid.IntRange(0, len(want)+8).Draw(run, "offset")
	for _, start := range []int{0, offset, len(want) + 1} {
		got, err := readTranscript(store, runID, int64(start))
		if err != nil || !bytes.Equal(got, want[min(start, len(want)):]) {
			run.Fatalf(
				"transcript at %d = %x, %v; full transcript should be %x", start, got, err, want,
			)
		}
	}
}

func TestStoreTranscriptErrors(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	store := agentstore.New(root)
	release, lockErr := store.Lock(t.Context(), "missing")
	if release != nil {
		_ = release()
	}

	_, sizeErr := store.TranscriptSize("missing")
	_, openErr := readTranscript(store, "missing", 0)

	for _, err := range []error{lockErr, sizeErr, openErr, store.AppendTranscript("missing", nil)} {
		if !errors.Is(err, agentrun.ErrNotFound) {
			t.Errorf("unknown run returned %v, want ErrNotFound", err)
		}
	}

	_, err := os.Stat(filepath.Join(root, "missing"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("unknown run created a folder: %v", err)
	}

	_, err = readTranscript(store, "missing", -1)
	if !errors.Is(err, os.ErrInvalid) {
		t.Errorf("negative offset returned %v, want os.ErrInvalid", err)
	}
}

const (
	lockChildFolder = "AFAKT_TEST_AGENTSTORE_LOCK_FOLDER"
	lockReady       = "locked"
)

func TestStoreLock(t *testing.T) {
	t.Parallel()

	const runID = "run1"

	if folder := os.Getenv(lockChildFolder); folder != "" {
		holdRunLock(t, folder, runID)

		return
	}

	folder := t.TempDir()
	store := agentstore.New(folder)

	err := store.SaveLaunch(sampleLaunch(runID, time.Now().UTC()))
	if err != nil {
		t.Fatal(err)
	}

	child := startLockChild(t, folder)

	checkLockWait(t, store, runID)

	err = child.Process.Kill()
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	release, err := store.Lock(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}

	err = release()
	if err != nil {
		t.Fatal(err)
	}
}

func checkLockWait(t *testing.T, store *agentstore.Store, runID string) {
	t.Helper()

	synctest.Test(t, func(t *testing.T) {
		const wait = 100 * time.Millisecond

		ctx, cancel := context.WithTimeout(t.Context(), wait)
		defer cancel()

		start := time.Now()
		release, err := store.Lock(ctx, runID)
		if release != nil {
			_ = release()
		}

		elapsed := time.Since(start)
		timely := elapsed >= wait && elapsed <= time.Second

		if release != nil || !errors.Is(err, context.DeadlineExceeded) || !timely {
			t.Errorf(
				"contended lock returned after %s with %v, want deadline exceeded within one second",
				elapsed,
				err,
			)
		}
	})
}

func holdRunLock(t *testing.T, folder, runID string) {
	t.Helper()

	release, err := agentstore.New(folder).Lock(t.Context(), runID)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = release() }()

	_, err = os.Stdout.WriteString(lockReady)
	if err != nil {
		t.Fatal(err)
	}

	_, err = io.Copy(io.Discard, os.Stdin)
	if err != nil {
		t.Fatal(err)
	}
}

func startLockChild(t *testing.T, folder string) *exec.Cmd {
	t.Helper()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)

	//nolint:gosec // This test binary.
	command := exec.CommandContext(
		ctx,
		self,
		"-test.run=^TestStoreLock$",
	)
	command.Env = append(command.Environ(), lockChildFolder+"="+folder)
	command.Stderr = os.Stderr

	// Keep the pipe open so the child waits until the parent kills it.
	_, err = command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}

	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	err = command.Start()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		cancel()

		_ = command.Wait()
	})

	var marker [len(lockReady)]byte

	_, err = io.ReadFull(stdout, marker[:])
	if err != nil || string(marker[:]) != lockReady {
		t.Fatalf("child lock readiness = %q, %v", marker, err)
	}

	return command
}
