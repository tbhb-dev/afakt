// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Exercise the private stop fallback.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// fakeSupervisor ignores SIGTERM and has a managed boot's records and socket.
func fakeSupervisor(t *testing.T) (*guest, *net.UnixListener, *os.Process) {
	t.Helper()

	// t.TempDir is too long for a socket address under Bazel.
	dir, err := os.MkdirTemp("/tmp", "stop") //nolint:usetesting // See above.
	check := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	check(err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	handle := new(guest)
	handle.dir, handle.done, handle.key = dir, make(chan struct{}), make([]byte, keySize)
	handle.owner = workload.Owner{WorkloadID: "workload", Generation: 1}

	// The test's context ends before cleanup, which kills the process.
	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", "trap '' TERM; echo; exec sleep 60")
	output, err := cmd.StdoutPipe()
	check(err)
	check(cmd.Start())

	if output != nil {
		_, err = output.Read(make([]byte, 1)) // The trap is set.
		check(err)
	}

	go func() { _ = cmd.Wait(); close(handle.done) }()

	t.Cleanup(func() { <-handle.done })

	var record boot

	record.Key = handle.key
	check(writeBoot(dir, record))
	check(os.WriteFile(filepath.Join(dir, workDisk), nil, privateFile))
	check(writeFence(filepath.Join(dir, fenceRecord), handle.owner))
	check(recordProcess(dir, cmd.Process.Pid))

	address := &net.UnixAddr{Name: filepath.Join(dir, "control"), Net: "unix"}
	listener, err := net.ListenUnix("unix", address)
	check(err)
	t.Cleanup(func() { _ = listener.Close() })

	return handle, listener, cmd.Process
}

// Only a silent, recorded supervisor is ended, and managed disks always stay.
func TestStopFallback(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*guest, net.Listener) error{
		"silent": func(*guest, net.Listener) error { return nil },
		"reused process ID": func(handle *guest, _ net.Listener) error {
			path := filepath.Join(handle.dir, processRecord)
			data, err := os.ReadFile(path) //nolint:gosec // The test's own directory.

			// The same process ID with another start time.
			//nolint:gosec // The test's own directory.
			return errors.Join(err, os.WriteFile(path, append(data, '1'), privateFile))
		},
		"another boot": func(handle *guest, _ net.Listener) error {
			handle.key = bytes.Repeat([]byte{1}, keySize)

			return nil
		},
		"newer owner": func(handle *guest, _ net.Listener) error {
			newer := handle.owner
			newer.Generation++

			return writeFence(filepath.Join(handle.dir, fenceRecord), newer)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handle, listener, _ := fakeSupervisor(t)
			changed := change(handle, listener)
			start := time.Now()
			err := handle.Shutdown(t.Context())

			want, ended := workload.ErrStopped, false
			if name == "silent" {
				want, ended = workload.ErrUnsaved, true
			}

			_, statErr := os.Stat(filepath.Join(handle.dir, workDisk))
			if changed != nil || statErr != nil || !errors.Is(err, want) ||
				handle.exited(100*time.Millisecond) != ended ||
				(handle.stops.Load() > 0) != ended || time.Since(start) > 3*time.Second {
				t.Fatalf("shutdown: %v after %v, %v, %v", err, time.Since(start), changed, statErr)
			}
		})
	}
}

// answer accepts one stop slowly, refuses any other, then saves and exits.
func answer(listener *net.UnixListener, process *os.Process) {
	conn, err := listener.Accept()
	if err != nil {
		return
	}

	defer func() { _ = conn.Close(); _ = process.Kill() }()

	go func() {
		for other, err := listener.Accept(); err == nil; other, err = listener.Accept() {
			_ = other.Close()
		}
	}()

	var (
		request [keySize + 2]byte // The key, 'F' and the operation.
		owner   workload.Owner
	)

	_, err = io.ReadFull(conn, request[:])
	if err != nil || json.NewDecoder(conn).Decode(&owner) != nil {
		return
	}

	for _, reply := range []byte{request[keySize+1], savedResult} {
		time.Sleep(400 * time.Millisecond)

		_, _ = conn.Write([]byte{reply})
	}
}

func answering(_ *guest, listener *net.UnixListener, process *os.Process) {
	go answer(listener, process)
}

// twoShutdowns starts a second shutdown while the first one runs.
//
//nolint:revive // Matches the method expressions beside it.
func twoShutdowns(handle *guest, ctx context.Context) error {
	first := make(chan error, 1)
	go func() { first <- handle.Shutdown(ctx) }()

	time.Sleep(200 * time.Millisecond)

	return errors.Join(handle.Shutdown(ctx), <-first)
}

// A stop outlasts its caller, and only a supervisor that's silent is signalled.
func TestStopRunsToItsEnd(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		setup func(*guest, *net.UnixListener, *os.Process)
		stop  func(*guest, context.Context) error
		want  error
		kept  bool // The managed disk.
	}{
		"cancelled shutdown": {nil, (*guest).Shutdown, workload.ErrUnsaved, true},
		"cancelled kill":     {nil, (*guest).Kill, nil, false},
		"unmanaged": {
			func(handle *guest, _ *net.UnixListener, _ *os.Process) { handle.owner.Generation = 0 },
			(*guest).Shutdown, workload.ErrUnsaved, true,
		},
		"slow answer":   {answering, (*guest).Shutdown, nil, false},
		"two shutdowns": {answering, twoShutdowns, nil, false},
		// The handle reaches our own child though its record names another.
		"own child": {
			func(handle *guest, _ *net.UnixListener, process *os.Process) {
				handle.child = process
				_ = os.Remove(filepath.Join(handle.dir, processRecord))
			},
			(*guest).Shutdown, workload.ErrUnsaved, true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handle, listener, process := fakeSupervisor(t)
			if test.setup != nil {
				test.setup(handle, listener, process)
			}

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			time.AfterFunc(100*time.Millisecond, cancel)

			err := test.stop(handle, ctx)

			_, statErr := os.Stat(filepath.Join(handle.dir, workDisk))
			if !errors.Is(err, test.want) || (statErr == nil) != test.kept ||
				!handle.exited(100*time.Millisecond) || handle.stops.Load() == 0 {
				t.Fatalf("stop: %v, disk: %v, stops %d", err, statErr, handle.stops.Load())
			}
		})
	}
}

// A launch that fails ends a supervisor that it started, and no adopted one,
// which keeps running with its managed disk.
func TestAbandon(t *testing.T) {
	t.Parallel()

	ready := (*guest).ready
	authorize := func(handle *guest, ctx context.Context) error { return handle.authorize(ctx, 'B') }

	for name, test := range map[string]struct {
		launch  func(*guest, context.Context) error
		started bool
		want    error
	}{
		"adopted, not ready":      {ready, false, context.DeadlineExceeded},
		"adopted, not authorized": {authorize, false, workload.ErrStopped},
		"started, not ready":      {ready, true, context.DeadlineExceeded},
		"started, not authorized": {authorize, true, workload.ErrStopped},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handle, _, process := fakeSupervisor(t) // It accepts and never answers.
			if test.started {
				handle.child = process
			}

			ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
			defer cancel()

			err := test.launch(handle, ctx)

			_, statErr := os.Stat(filepath.Join(handle.dir, workDisk))
			if !errors.Is(err, test.want) || handle.exited(100*time.Millisecond) != test.started ||
				(!test.started && statErr != nil) {
				t.Fatalf("launch: %v, disk: %v", err, statErr)
			}
		})
	}
}
