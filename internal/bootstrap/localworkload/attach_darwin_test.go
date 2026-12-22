// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Share the private provider setup.

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const silentID = "silent"

// silentSupervisor holds the owner lock of a running workload. It never answers
// a health check, and ends when it's told to stop. The channel closes then.
func silentSupervisor(t *testing.T) <-chan struct{} {
	t.Helper()

	check := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}

	// t.TempDir is too long for a socket address under Bazel.
	assets, err := os.MkdirTemp("/tmp", "att") //nolint:usetesting // See above.
	check(err)
	t.Cleanup(func() { _ = os.RemoveAll(assets) })
	t.Setenv("AFAKT_VM_ASSETS", assets)

	local, err := provider()
	check(err)

	dir := local.Folder(silentID)
	check(os.MkdirAll(dir, 0o700))

	record := struct {
		Managed bool
		Assets  string
		Spec    workload.WorkloadSpec
		Key     []byte
	}{Managed: false, Assets: assets, Spec: workload.WorkloadSpec{}, Key: make([]byte, 32)}
	record.Spec.Labels = map[string]string{workloadLabel: silentID}

	//nolint:musttag // The private launch schema of the supervisor.
	data, err := json.Marshal(record)
	check(err)
	check(os.WriteFile(filepath.Join(dir, "spec"), data, 0o600))

	//nolint:gosec // The test's own directory.
	lock, err := os.OpenFile(filepath.Join(dir, "owner"), os.O_CREATE|os.O_RDWR, 0o600)
	check(err)
	check(unix.Flock(int(lock.Fd()), unix.LOCK_EX))

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", filepath.Join(dir, "control"))
	check(err)

	ended := make(chan struct{})
	end := sync.OnceFunc(func() { _ = lock.Close(); close(ended) })

	t.Cleanup(func() { _ = listener.Close(); end() })

	go func() {
		for conn, err := listener.Accept(); err == nil; conn, err = listener.Accept() {
			go serveSilently(conn, end)
		}
	}()

	return ended
}

// serveSilently accepts a stop, and reads any other request without a reply.
func serveSilently(conn net.Conn, end func()) {
	defer func() { _ = conn.Close() }()

	var request [33]byte // The key and the operation.

	_, err := io.ReadFull(conn, request[:])
	if err != nil {
		return
	}

	if request[32] == 'K' || request[32] == 'S' {
		_, _ = conn.Write(request[32:])
		end()

		return
	}

	_, _ = io.Copy(io.Discard, conn)
}

func stillRunning(t *testing.T, ended <-chan struct{}) {
	t.Helper()

	select {
	case <-ended:
		t.Fatal("the command stopped a workload that was already running")
	case <-time.After(100 * time.Millisecond):
	}
}

//nolint:paralleltest // Sets the environment.
func TestInterruptedExecLeavesWorkload(t *testing.T) {
	ended := silentSupervisor(t)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	time.AfterFunc(2*time.Second, cancel)

	_, err := (Workloads{}).Exec(ctx, silentID, []string{"true"}, io.Discard, io.Discard)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("exec: %v", err)
	}

	stillRunning(t, ended)
}

// exec and shell give up on a silent guest after answerWait, and leave it.
//
//nolint:paralleltest // Sets the environment.
func TestSilentWorkload(t *testing.T) {
	for name, attach := range map[string]func(context.Context) error{
		"exec": func(ctx context.Context) error {
			_, err := (Workloads{}).Exec(ctx, silentID, []string{"true"}, io.Discard, io.Discard)

			return err
		},
		"shell": func(ctx context.Context) error {
			_, err := (Workloads{}).Shell(ctx, silentID, "", nil, io.Discard, io.Discard)

			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			ended := silentSupervisor(t)
			start := time.Now()
			err := attach(t.Context())

			took := time.Since(start)
			if !errors.Is(err, errSilent) || took < answerWait || took > answerWait+5*time.Second {
				t.Fatalf("after %v: %v", took, err)
			}

			stillRunning(t, ended)
		})
	}
}

//nolint:paralleltest // Sets the environment.
func TestDeleteSilentWorkload(t *testing.T) {
	ended := silentSupervisor(t)
	start := time.Now()

	err := (Workloads{}).Delete(t.Context(), silentID)
	if err != nil || time.Since(start) > 5*time.Second {
		t.Fatalf("delete after %v: %v", time.Since(start), err)
	}

	select {
	case <-ended:
	default:
		t.Fatal("the workload still runs")
	}
}
