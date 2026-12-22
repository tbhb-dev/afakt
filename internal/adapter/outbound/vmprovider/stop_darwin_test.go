// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Exercise the private stop fallback.

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// fakeSupervisor runs a shell in its own session, with a child, that ignores
// SIGTERM, and records it the way a supervisor's boot record does.
func fakeSupervisor(t *testing.T, generation uint64) (*guest, int) {
	t.Helper()

	handle := &guest{
		dir:      socketDir(t),
		key:      make([]byte, keySize),
		done:     make(chan struct{}),
		owner:    workload.Owner{WorkloadID: "workload", Generation: generation},
		stopping: atomic.Bool{},
	}

	const script = "trap '' TERM; sleep 60 & echo $!; wait"

	cmd := exec.CommandContext(t.Context(), "/bin/sh", "-c", script)
	cmd.SysProcAttr = new(syscall.SysProcAttr)
	cmd.SysProcAttr.Setsid = true

	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	err = cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	line, err := bufio.NewReader(output).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}

	var child int

	err = json.Unmarshal([]byte(line), &child)
	if err != nil {
		t.Fatal(err)
	}

	go func() { _ = cmd.Wait(); close(handle.done) }()

	t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); <-handle.done })

	writeRecords(t, handle, cmd.Process.Pid)

	return handle, child
}

// socketDir keeps the socket path below the Unix address limit under Bazel.
func socketDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "stop") //nolint:usetesting // t.TempDir is too long.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	return dir
}

func writeRecords(t *testing.T, handle *guest, pid int) {
	t.Helper()

	var record boot

	record.Key = handle.key

	//nolint:musttag // The private launch schema.
	spec, err := json.Marshal(record)
	if err == nil {
		err = errors.Join(
			os.WriteFile(filepath.Join(handle.dir, "spec"), spec, privateFile),
			os.WriteFile(filepath.Join(handle.dir, "work"), nil, privateFile),
			writeFence(filepath.Join(handle.dir, fenceRecord), handle.owner),
			recordProcess(handle.dir, pid),
		)
	}

	if err != nil {
		t.Fatal(err)
	}
}

// silent listens on the control socket and never answers.
func silent(t *testing.T, handle *guest) {
	t.Helper()

	address := &net.UnixAddr{Name: filepath.Join(handle.dir, "control"), Net: "unix"}

	listener, err := net.ListenUnix("unix", address)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = listener.Close() })
}

func alive(pid int) bool { return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }

func TestSilentSupervisor(t *testing.T) {
	t.Parallel()

	handle, child := fakeSupervisor(t, 0)
	silent(t, handle)

	start := time.Now()

	err := handle.Kill(t.Context())
	if err != nil || time.Since(start) > 3*time.Second {
		t.Fatalf("kill: %v after %v", err, time.Since(start))
	}

	// launchd reaps the orphaned child a moment later.
	for alive(child) && time.Since(start) < 5*time.Second {
		time.Sleep(retryDelay)
	}

	if alive(child) {
		t.Fatal("the supervisor's child is still running")
	}
}

// A forced shutdown of a managed guest says so and keeps its disks.
func TestUnsavedShutdown(t *testing.T) {
	t.Parallel()

	handle, _ := fakeSupervisor(t, 1)
	silent(t, handle)

	err := handle.Shutdown(t.Context())
	if !errors.Is(err, workload.ErrUnsaved) {
		t.Fatalf("shutdown: %v", err)
	}

	_, err = os.Stat(filepath.Join(handle.dir, "work"))
	if err != nil {
		t.Fatal(err)
	}
}

func TestFallbackChecksTheBootRecord(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*guest) error{
		"reused process ID": func(handle *guest) error {
			pid, err := os.ReadFile(filepath.Join(handle.dir, processRecord))

			path := filepath.Join(handle.dir, processRecord)

			//nolint:gosec // Inside the test's own directory.
			return errors.Join(err, os.WriteFile(path, append(pid, '1'), privateFile))
		},
		"another boot": func(handle *guest) error {
			handle.key = []byte("another")

			return nil
		},
		"newer owner": func(handle *guest) error {
			newer := handle.owner
			newer.Generation++

			return writeFence(filepath.Join(handle.dir, fenceRecord), newer)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handle, child := fakeSupervisor(t, 1)

			err := change(handle)
			if err != nil {
				t.Fatal(err)
			}

			err = handle.end()
			if !errors.Is(err, workload.ErrStopped) || !alive(child) {
				t.Fatalf("signalled an unnamed process: %v", err)
			}
		})
	}
}
