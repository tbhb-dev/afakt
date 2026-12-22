// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rpc_test

import (
	"io"
	"net"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

// A guest that answers neither pings nor new calls keeps its host session. It
// connects only once, so closing the session would end it.
func TestSilentGuestKeepsSession(t *testing.T) {
	t.Parallel()

	local, remote := net.Pipe()

	go func() { _, _ = io.Copy(io.Discard, remote) }()

	host, err := rpc.New(local, false)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = host.Close(); _ = remote.Close() })

	var empty rpc.Request

	conn, err := host.Call("Health", empty, time.Second)
	if err != nil || conn == nil {
		t.Fatal(err)

		return
	}

	_ = conn.Close()

	// A keepalive would end the session after 10 seconds, and an unanswered
	// call after 5.
	select {
	case <-host.CloseChan():
		t.Fatal("silence closed the session")
	case <-time.After(12 * time.Second):
	}
}
