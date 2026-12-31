// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"testing"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

const killSignal = "KILL"

func isMainKill(params guestv1.SignalParams) bool {
	return params.Signal == killSignal && params.Container != nil && *params.Container == mainName
}

// startLockHolder starts a stand-in worker, whose supervisor kills it and holds
// the locks until stdin closes.
func startLockHolder(
	ctx context.Context, provider Provider, lock *files.Lock,
) (io.WriteCloser, func() error, error) {
	const script = `exec 9<&0; sh -c 'kill -KILL "$1" && echo && read line' sh "$$" <&9 & wait`

	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", script)

	stdin, err := cmd.StdinPipe()

	if err != nil || stdin == nil {
		return nil, nil, errors.Join(err, lock.Unlock())
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, errors.Join(err, stdin.Close(), lock.Unlock())
	}

	err = provider.startSupervisor(cmd, lock, "first")
	if err != nil {
		return nil, nil, errors.Join(err, stdin.Close(), lock.Unlock())
	}

	_, err = io.ReadFull(stdout, make([]byte, 1))
	if err != nil {
		return nil, nil, errors.Join(err, stdin.Close(), cmd.Wait(), lock.Unlock())
	}

	return stdin, cmd.Wait, nil
}

func createExclusiveLock(t *testing.T, path string) *files.Lock {
	t.Helper()

	err := atomicfile.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	lock, err := files.TryLock(path, files.Exclusive)
	if err != nil || lock == nil {
		t.Fatalf("lock: %v", err)

		return nil // For the nil analyzer.
	}

	return lock
}

func assertLockHeld(t *testing.T, path string) {
	t.Helper()

	held, err := files.TryLock(path, files.Shared)
	if !errors.Is(err, files.ErrLocked) {
		if held != nil {
			_ = held.Unlock()
		}

		t.Fatalf("lock while child runs: %v, want %v", err, files.ErrLocked)
	}
}

// A supervisor holds its workload's owner lock after the process that started it
// closes its own end. go-testing-023: real child process and OS flock boundary
// require real time outside a synctest bubble; ctx bounds the child.
func TestSupervisorHoldsTheLock(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), stopLimit)
	defer cancel()

	path := filepath.Join(t.TempDir(), ownerLock)

	var provider Provider

	provider.State, provider.client = filepath.Dir(path), &Client{Remove: true, Worker: "alpha"}

	lock := createExclusiveLock(t, path)
	if lock == nil {
		return // Unreachable after createExclusiveLock.
	}

	stdin, wait, err := startLockHolder(ctx, provider, lock)
	if err != nil || stdin == nil || wait == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	t.Cleanup(func() { _ = stdin.Close(); _ = wait() })

	err = lock.Close()
	if err != nil {
		t.Fatal(err)
	}

	assertLockHeld(t, path)

	assertLockHeld(t, provider.workerLock("alpha"))

	err = stdin.Close()
	if err != nil {
		t.Fatal(err)
	}

	slot, err := files.WaitLock(ctx, provider.workerLock("alpha"), files.Exclusive)
	if err != nil || slot == nil || slot.Unlock() != nil {
		t.Fatal(err)
	}
}
