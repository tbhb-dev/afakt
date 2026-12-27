// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private stop fallback.

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Tells the errortype analyzer that syscall.Errno is compared by value.
var _ error = syscall.Errno(0)

// closeAfter accepts one connection, reads count bytes of it and ends it. Go can
// leak an accepted descriptor on macOS to a child that another test starts, so
// shut the socket down: closing alone might not reach the peer.
func closeAfter(listener *net.UnixListener, count int64) {
	go func() {
		conn, err := listener.AcceptUnix()
		if err == nil {
			_, _ = io.CopyN(io.Discard, conn, count)
			_, _ = conn.CloseRead(), conn.CloseWrite()
			_ = conn.Close()
		}
	}()
}

// beforeWrite closes the supervisor's end before the request is written. A
// write fails only once every descriptor is closed, so no child may fork here.
func beforeWrite(handle *guest, listener *net.UnixListener) {
	handle.dialed = func() {
		syscall.ForkLock.RLock()
		defer syscall.ForkLock.RUnlock()

		conn, err := listener.Accept() // The connection is already waiting.
		if err == nil {
			_ = conn.Close()
		}
	}
}

// A supervisor that refuses is never signalled.
func TestStopNeverSignals(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*guest, *net.UnixListener){
		"closed before the write": beforeWrite,
		"unmanaged, before the write": func(handle *guest, listener *net.UnixListener) {
			handle.owner.Generation = 0
			beforeWrite(handle, listener)
		},
		"closed with the request unread": func(_ *guest, listener *net.UnixListener) {
			closeAfter(listener, 1)
		},
		"closed after the key": func(_ *guest, listener *net.UnixListener) {
			closeAfter(listener, control.KeySize+1)
		},
		"closed after the operation": func(_ *guest, listener *net.UnixListener) {
			closeAfter(listener, control.KeySize+2)
		},
		"unmanaged, after the key": func(handle *guest, listener *net.UnixListener) {
			handle.owner.Generation = 0

			closeAfter(listener, control.KeySize+1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handle, listener, _ := fakeSupervisor(t)
			change(handle, listener)
			err := handle.Shutdown(t.Context())

			_, statErr := os.Stat(handle.dir + "/" + workDisk)
			if !errors.Is(err, workload.ErrStopped) || statErr != nil ||
				handle.exited(100*time.Millisecond) || handle.stops.Load() != 0 {
				t.Fatalf("shutdown: %v, disk: %v", err, statErr)
			}
		})
	}
}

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

// A launch that asks for open egress is refused before it leaves anything behind.
func TestOpenEgressUnsupported(t *testing.T) {
	t.Parallel()
	state := filepath.Join(t.TempDir(), "run")

	var provider Provider

	var spec workload.WorkloadSpec

	provider.State = state
	spec.Egress = workload.EgressOpen

	guest, err := provider.Launch(t.Context(), spec)
	if guest != nil || !errors.Is(err, workload.ErrUnsupported) ||
		!strings.Contains(err.Error(), "open egress on a local workload") {
		t.Fatalf("expected unsupported open egress, got %v, %v", guest, err)
	}

	_, err = os.Stat(state)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("launch created state: %v", err)
	}
}
