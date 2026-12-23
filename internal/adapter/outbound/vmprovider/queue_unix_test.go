// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package vmprovider //nolint:testpackage // Exercise the private stop fallback.

import (
	"errors"
	"net"
	"os"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Tells the errortype analyzer that syscall.Errno is compared by value.
var _ error = syscall.Errno(0)

// fillQueue connects until the listener's queue refuses, and reports how many
// connections wait in it.
func fillQueue(t *testing.T, listener *net.UnixListener) int {
	t.Helper()

	raw, err := listener.SyscallConn()
	if err == nil {
		err = raw.Control(func(fd uintptr) {
			_ = unix.Listen(int(fd), 1)
		})
	}

	if err != nil {
		t.Fatal(err)
	}

	for count := range 1024 {
		conn, err := net.DialUnix(unixNet, nil, &net.UnixAddr{
			Name: listener.Addr().String(), Net: unixNet,
		})
		if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.EAGAIN) {
			return count
		}

		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = conn.Close() })
	}

	t.Fatal("the queue never filled")

	return 0
}

// A live supervisor that doesn't listen is silent, whoever started it.
func TestStopSignalsNotListening(t *testing.T) {
	t.Parallel()

	full := func(t *testing.T, listener *net.UnixListener) {
		t.Helper()
		fillQueue(t, listener)
	}
	missing := func(t *testing.T, listener *net.UnixListener) {
		t.Helper()

		err := os.Remove(listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
	}

	for name, test := range map[string]struct {
		unhear func(*testing.T, *net.UnixListener)
		child  bool
	}{
		"adopted, queue full": {full, false},
		"adopted, no socket":  {missing, false},
		"child, queue full":   {full, true},
		"child, no socket":    {missing, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handle, listener, process := fakeSupervisor(t)
			if test.child {
				handle.child = process
			}

			test.unhear(t, listener)

			err := handle.Shutdown(t.Context())

			_, statErr := os.Stat(handle.dir + "/" + workDisk)
			if !errors.Is(err, workload.ErrUnsaved) || statErr != nil || !handle.exited(0) {
				t.Fatalf("shutdown: %v, disk: %v", err, statErr)
			}
		})
	}
}

// A queue that's full only for a moment costs the supervisor nothing.
func TestStopRedialsFullQueue(t *testing.T) {
	t.Parallel()

	handle, listener, process := fakeSupervisor(t)
	waiting := fillQueue(t, listener)

	time.AfterFunc(200*time.Millisecond, func() {
		for range waiting {
			conn, err := listener.Accept()
			if err == nil {
				_ = conn.Close()
			}
		}

		answer(listener, process, 0)
	})

	err := handle.Shutdown(t.Context())
	if err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}
