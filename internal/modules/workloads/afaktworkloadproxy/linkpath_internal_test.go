// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"bytes"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/osdrivers/proxysandbox/host"
)

// The proxy dials the server's socket at the path that its system's sandbox takes, which on macOS has no link in it.
func TestTheServersSocketIsDialedAsTheSandboxTakesIt(t *testing.T) {
	t.Parallel()

	// On macOS, /tmp is a link.
	const socket = "/tmp/link.sock"

	document, _ := linkKeys(t)
	document.ServerSocket = socket

	var sent bytes.Buffer

	err := document.Encode(&sent)
	if err != nil {
		t.Fatal(err)
	}

	module, err := New(quiet(&sent))
	if err != nil || module == nil {
		t.Fatal(err)

		return
	}

	if module.document.ServerSocket != host.LinkPath(socket) {
		t.Errorf("got %q", module.document.ServerSocket)
	}
}
