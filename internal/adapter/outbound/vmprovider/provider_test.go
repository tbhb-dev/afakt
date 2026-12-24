// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private supervisor protocol.

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
	"go.tbhb.dev/afakt/internal/support/files"
)

// Each of these is refused before anything reaches a supervisor.
func TestEarlyRefusals(t *testing.T) {
	t.Parallel()

	handle, plan, provider := new(guest), new(boot), new(Provider)

	// Nothing can be made under a device.
	handle.logPath, plan.Socket = "/dev/null/log", "/dev/null/a/control"
	provider.Sockets = strings.Repeat("x", maxSocketPath)

	_, logErr := handle.openSupervisorLog()
	_, listenErr := plan.listen(nil)
	deep := provider.CheckControlPath()

	if logErr == nil || listenErr == nil || !errors.Is(deep, os.ErrInvalid) {
		t.Fatal(logErr, listenErr, deep)
	}
}

func TestSignalRetriesUnregisteredProcess(t *testing.T) {
	// Keep the socket path below the Unix address limit under Bazel.
	t.Setenv("TMPDIR", "/tmp")
	dir := t.TempDir()
	addr := &net.UnixAddr{Name: filepath.Join(dir, "control"), Net: unixNet}

	listener, err := net.ListenUnix(unixNet, addr)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = listener.Close() }()

	handle := new(guest)
	handle.dir, handle.done, handle.key = dir, make(chan struct{}), make([]byte, control.KeySize)
	proc := &guestProcess{
		g: handle, execID: "exec", done: make(chan struct{}),
		conn: nil, exit: workload.Exit{Code: 0}, err: nil,
	}

	// containerd reports each of these until it has started the process.
	replies := []rpc.Frame{
		{Offset: 0, Kind: "error", Data: []byte("ctr: process does not exist: not found")},
		{Offset: 0, Kind: "error", Data: []byte("ctr: process not created: failed precondition")},
		{Offset: 0, Kind: doneFrame, Data: nil},
	}

	result := make(chan error, 1)
	go func() { result <- proc.Signal(workload.Kill) }()

	for _, reply := range replies {
		_ = listener.SetDeadline(time.Now().Add(stopLimit))

		conn, err := listener.AcceptUnix()
		if err != nil || conn == nil {
			t.Fatalf("expected another signal attempt: %v, result %v", err, <-result)

			return
		}

		control.Authenticate(conn, handle.key, func(conn net.Conn, _ byte) {
			_, err = rpc.Read(conn)
			if err == nil {
				err = rpc.Send(conn, reply)
			}
		})

		if err != nil {
			t.Fatal(err)
		}
	}

	err = <-result
	if err != nil {
		t.Fatal(err)
	}
}

func TestLaunchRefusesOpenEgress(t *testing.T) {
	t.Parallel()

	var spec workload.WorkloadSpec

	spec.Egress = workload.EgressOpen

	_, err := new(Provider).Launch(t.Context(), spec)
	if !errors.Is(err, workload.ErrUnsupported) {
		t.Fatal(err)
	}
}

// A start that finds a live supervisor with its boot record adopts it, and
// removes the folder once that supervisor lets go of the lock.
func TestStartAdopts(t *testing.T) {
	t.Parallel()

	var plan boot

	plan.Key = make([]byte, control.KeySize)
	handle := new(guest)
	handle.dir, handle.done = t.TempDir(), make(chan struct{})
	lock := filepath.Join(handle.dir, ownerLock)

	err := errors.Join(writeBoot(handle.dir, plan), files.Create(lock))
	if err != nil {
		t.Fatal(err)
	}

	held, err := files.TryLock(lock, files.Exclusive)
	if err != nil || held == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	live, err := liveSupervisor(handle.dir)
	if !live || err != nil {
		t.Fatal("a held lock isn't a live supervisor", err)
	}

	err = new(Provider).start(t.Context(), handle, plan.Spec)
	if err != nil {
		t.Fatal(err)
	}

	err = held.Unlock()
	if err != nil {
		t.Fatal(err)
	}

	<-handle.done

	_, err = os.Stat(handle.dir)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the folder stayed", err)
	}
}
