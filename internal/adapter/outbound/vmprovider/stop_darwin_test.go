// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Exercise the private stop fallback.

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// fakeSupervisor ignores SIGTERM and has a managed boot's records and socket.
func fakeSupervisor(t *testing.T) (*guest, *net.UnixListener) {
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

	return handle, listener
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
			handle.key = make([]byte, keySize+1)

			return nil
		},
		"newer owner": func(handle *guest, _ net.Listener) error {
			newer := handle.owner
			newer.Generation++

			return writeFence(filepath.Join(handle.dir, fenceRecord), newer)
		},
		"refused": func(_ *guest, listener net.Listener) error {
			go func() {
				conn, err := listener.Accept()
				if err == nil {
					_ = conn.Close()
				}
			}()

			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handle, listener := fakeSupervisor(t)
			changed := change(handle, listener)
			start := time.Now()
			err := handle.Shutdown(t.Context())

			want, ended := workload.ErrStopped, false
			if name == "silent" {
				want, ended = workload.ErrUnsaved, true
			}

			_, statErr := os.Stat(filepath.Join(handle.dir, workDisk))
			if changed != nil || statErr != nil || !errors.Is(err, want) ||
				handle.exited(100*time.Millisecond) != ended || time.Since(start) > 3*time.Second {
				t.Fatalf("shutdown: %v after %v, %v, %v", err, time.Since(start), changed, statErr)
			}
		})
	}
}
