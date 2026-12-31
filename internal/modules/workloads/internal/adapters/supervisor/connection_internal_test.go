// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// The one connection that a boot takes from its guest.

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
)

// Safety: the guest shows no certificate, so the host takes one connection for each boot. From the moment that it
// has one, another gets nothing, also while the handshake of the first one still runs.
func TestASecondConnectionGetsNothing(t *testing.T) {
	t.Parallel()

	listener := localSocket(t.Context(), t, "guest")
	if listener == nil {
		t.Fatal("no socket")

		return
	}

	var dialer net.Dialer

	first, err := dialer.DialContext(t.Context(), "unix", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = first.Close() }()

	taken, err := acceptFile(t.Context(), listener)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = taken.Close() }()

	second, err := dialer.DialContext(t.Context(), "unix", listener.Addr().String())
	if err == nil {
		_ = second.Close()

		t.Error("the port takes a second connection")
	}
}

func localSocket(ctx context.Context, t *testing.T, name string) net.Listener {
	t.Helper()

	// Keep the Unix socket path short under Bazel's long test temporary paths.
	dir, err := os.MkdirTemp("/tmp", "afakt-")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	listener, err := new(net.ListenConfig).Listen(ctx, "unix", filepath.Join(dir, name))
	if err != nil || listener == nil {
		t.Fatal(err)

		return nil
	}

	t.Cleanup(func() { _ = listener.Close() })

	return listener
}
