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

// A peer that answers neither pings nor new calls keeps its session. The guest
// connects only once, so closing the session would end the workload.
func TestSilentGuestKeepsSession(t *testing.T) {
	t.Parallel()

	for name, guest := range map[string]bool{
		"host":  false,
		"guest": true,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			local, remote := net.Pipe()

			go func() { _, _ = io.Copy(io.Discard, remote) }()

			session, err := rpc.New(local, guest)
			if err != nil {
				t.Fatal(err)
			}

			t.Cleanup(func() { _ = session.Close(); _ = remote.Close() })

			if !guest {
				var empty rpc.Request

				conn, err := session.Call("Health", empty, time.Second)
				if err != nil || conn == nil {
					t.Fatal(err)

					return
				}

				_ = conn.Close()
			}

			// A keepalive would end the session after 10 seconds, and an unanswered
			// host call after 5.
			select {
			case <-session.CloseChan():
				t.Fatal("silence closed the session")
			case <-time.After(12 * time.Second):
			}
		})
	}
}
