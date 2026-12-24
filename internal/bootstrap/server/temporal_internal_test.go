// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"testing"

	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/config"
)

// Shutting Temporal down takes a second or more. If it still answers after stop,
// stop didn't wait for that.
func TestStopLeavesTemporal(t *testing.T) {
	t.Parallel()

	var addresses config.Addresses

	srv, err := startTemporal(t.Context(), addresses, "test")
	requireOK(t, err)

	srv.stop()

	var opts client.Options

	opts.HostPort, opts.Namespace = srv.address, srv.namespace

	conn, err := client.DialContext(t.Context(), opts)
	if err != nil {
		t.Fatal(err)

		return
	}

	conn.Close()
}
