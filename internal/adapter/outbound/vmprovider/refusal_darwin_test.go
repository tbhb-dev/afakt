// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Exercise the private stop fallback.

import (
	"errors"
	"io"
	"net"
	"os"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// closeListener also waits, because a child that another test is starting holds
// a copy of the descriptor until it execs.
func closeListener(listener *net.UnixListener) {
	_ = listener.Close()

	time.Sleep(50 * time.Millisecond)
}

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

// A supervisor that refuses, or that nobody can reach, is never signalled.
func TestStopNeverSignals(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*guest, *net.UnixListener){
		"closed before the write": beforeWrite,
		"unmanaged": func(handle *guest, listener *net.UnixListener) {
			handle.owner.Generation = 0
			beforeWrite(handle, listener)
		},
		"closed before accepting": func(handle *guest, listener *net.UnixListener) {
			handle.dialed = func() { closeListener(listener) }
		},
		"closed with the request unread": func(_ *guest, listener *net.UnixListener) {
			closeAfter(listener, 1)
		},
		"closed after the key": func(_ *guest, listener *net.UnixListener) {
			closeAfter(listener, keySize+1)
		},
		"closed after the operation": func(_ *guest, listener *net.UnixListener) {
			closeAfter(listener, keySize+2)
		},
		"nobody listens": func(_ *guest, listener *net.UnixListener) {
			listener.SetUnlinkOnClose(false) // Connecting gets ECONNREFUSED.
			closeListener(listener)
		},
		"no socket": func(_ *guest, listener *net.UnixListener) {
			closeListener(listener) // Connecting gets ENOENT.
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

// A launch can be cancelled before our own supervisor listens.
func TestStopEndsOwnChildNotListening(t *testing.T) {
	t.Parallel()

	handle, listener, process := fakeSupervisor(t)
	handle.child = process

	closeListener(listener)

	err := handle.Kill(t.Context())
	if err != nil || !handle.exited(0) {
		t.Fatalf("kill: %v", err)
	}
}
