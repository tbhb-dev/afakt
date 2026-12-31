// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package files_test

import (
	"errors"
	"net"
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

func TestRemoveLeftoverSocket(t *testing.T) {
	t.Chdir(t.TempDir()) // The whole path can be too long for a socket.

	const socket, other = "s", "other"

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)

		return
	}

	unix, ok := listener.(*net.UnixListener)
	if !ok {
		t.Fatalf("listener is a %T", listener)

		return
	}

	// As after a kill, the file stays when the program's handle closes.
	unix.SetUnlinkOnClose(false)

	err = errors.Join(
		os.WriteFile(other, nil, 0o600),
		files.RemoveLeftoverSocket(t.Context(), socket, sockets.Dial),
		files.RemoveLeftoverSocket(t.Context(), other, sockets.Dial),
		files.RemoveLeftoverSocket(t.Context(), "missing", sockets.Dial),
	)
	if err != nil {
		t.Fatal(err)
	}

	_, answered := os.Lstat(socket)
	_, kept := os.Lstat(other)

	if answered != nil || kept != nil {
		t.Fatalf("removed an answering socket or another file: %v, %v", answered, kept)
	}

	err = errors.Join(
		listener.Close(),
		files.RemoveLeftoverSocket(t.Context(), socket, sockets.Dial),
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = os.Lstat(socket)
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the leftover socket stays: %v", err)
	}
}
