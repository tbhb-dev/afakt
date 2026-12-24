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
)

// Each of these is refused before anything reaches a supervisor.
func TestEarlyRefusals(t *testing.T) {
	t.Parallel()

	handle, plan := new(guest), new(boot)
	spec, provider := new(workload.WorkloadSpec), new(Provider)

	// Nothing can be made under a device.
	handle.logPath, plan.Socket = "/dev/null/log", "/dev/null/a/control"
	spec.Egress, provider.Sockets = workload.EgressOpen, strings.Repeat("x", maxSocketPath)

	_, logErr := handle.openSupervisorLog()
	_, listenErr := plan.listen(nil)
	_, launchErr := provider.Launch(t.Context(), *spec)
	deep := provider.CheckControlPath()

	if logErr == nil || listenErr == nil ||
		!errors.Is(launchErr, workload.ErrUnsupported) || !errors.Is(deep, os.ErrInvalid) {
		t.Fatal(logErr, listenErr, launchErr, deep)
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
