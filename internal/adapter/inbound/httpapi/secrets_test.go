// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi_test

import (
	"net"
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
)

// Only a Unix socket shows its caller, so no other connection passes for the user's.
func TestSameUser(t *testing.T) {
	t.Parallel()

	//nolint:usetesting // Bazel's own folder is too long for a socket.
	folder, err := os.MkdirTemp("/tmp", "afakt")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	for network, address := range map[string]string{"unix": folder + "/s", "tcp": "127.0.0.1:0"} {
		var listen net.ListenConfig

		listener, err := listen.Listen(t.Context(), network, address)
		if err != nil || listener == nil {
			t.Fatal(err)

			return
		}

		defer func() { _ = listener.Close() }()

		conn, err := new(net.Dialer).DialContext(t.Context(), network, listener.Addr().String())
		if err != nil || conn == nil {
			t.Fatal(err)

			return
		}

		defer func() { _ = conn.Close() }()

		want := network == "unix" && os.Geteuid() >= 0 // Windows has no user IDs.
		if httpapi.SameUser(conn) != want {
			t.Errorf("%s: not %t", network, want)
		}
	}
}
