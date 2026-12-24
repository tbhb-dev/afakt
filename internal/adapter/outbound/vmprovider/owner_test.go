// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private boot plan.

import (
	"errors"
	"net"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

// fakeGuest answers every call with the exit status code and reports the request.
func fakeGuest(t *testing.T, code string) (rpc.Session, <-chan rpc.Request) {
	t.Helper()

	hostConn, guestConn := net.Pipe()

	host, hostErr := rpc.New(hostConn, false)
	peer, peerErr := rpc.New(guestConn, true)

	err := errors.Join(hostErr, peerErr)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = host.Close(); _ = peer.Close() })

	requests := make(chan rpc.Request, 1)

	go func() {
		_ = peer.Serve(func(conn net.Conn, _ string, req rpc.Request) error {
			requests <- req

			return rpc.Send(conn, rpc.Frame{Offset: 0, Kind: "exit", Data: []byte(code)})
		})
	}()

	return host, requests
}

func TestOwnWorkspace(t *testing.T) {
	t.Parallel()

	for code, want := range map[string]error{"0": nil, "1": errWorkspaceOwner} {
		session, requests := fakeGuest(t, code)

		var plan boot

		err := plan.ownWorkspace(session)
		if !errors.Is(err, want) {
			t.Fatalf("exit %s: got %v, want %v", code, err, want)
		}

		req := <-requests
		want := []string{"chown", "1000:1000", "/workspace"}

		if !req.Root || !slices.Equal(req.Command.Args, want) {
			t.Fatalf("request: %+v", req)
		}
	}
}

func TestOwnWorkspaceLeavesManaged(t *testing.T) {
	t.Parallel()

	session, requests := fakeGuest(t, "0")

	var plan boot

	plan.Managed = true

	err := plan.ownWorkspace(session)
	if err != nil || len(requests) != 0 {
		t.Fatalf("managed workload: %d requests, %v", len(requests), err)
	}
}
