// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private replay of a main process.

import (
	"bytes"
	"errors"
	"net"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

// The guest's words about the workspace can end up on a terminal, so they come cut
// and quoted.
func TestOwnWorkspaceQuotesGuest(t *testing.T) {
	t.Parallel()

	local, remote := net.Pipe()
	host, hostErr := rpc.New(local, false)
	guest, guestErr := rpc.New(remote, true)

	if errors.Join(hostErr, guestErr) != nil {
		t.Fatal(hostErr, guestErr)
	}

	t.Cleanup(func() { _ = host.Close(); _ = guest.Close() })

	go func() {
		_ = guest.Serve(func(net.Conn, string, rpc.Request) error {
			//nolint:err113 // A guest's text.
			return errors.New("no\x1b[2J\n" + strings.Repeat("x", 1000))
		})
	}()

	err := new(boot).ownWorkspace(host)
	if err == nil || len(err.Error()) > 300 ||
		!strings.HasPrefix(err.Error(), `workspace owner was not set: "no\x1b[2J\nxxx`) {
		t.Fatalf("%.99v", err)
	}
}

// A stream that ends inside the log leaves the offset for the next call.
func TestReplayOffset(t *testing.T) {
	t.Parallel()

	var log, out bytes.Buffer

	err := rpc.Send(&log, rpc.Frame{Offset: 4, Kind: "stdout", Data: []byte("out")})

	var next uint64

	_, cut := readOutput(&log, &out, &out, &next)
	if err != nil || !errors.Is(cut, errCut) || next != 5 || out.String() != "out" {
		t.Fatal(err, cut, next, out.String())
	}
}
