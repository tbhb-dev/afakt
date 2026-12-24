// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rpc_test

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

// A peer that answers neither pings nor new calls keeps its session.
func TestSilentGuestKeepsSession(t *testing.T) {
	t.Parallel()

	for name, guest := range map[string]bool{"host": false, "guest": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				local, remote := net.Pipe()
				defer func() { _ = remote.Close() }()

				go func() { _, _ = io.Copy(io.Discard, remote) }()

				session, err := rpc.New(local, guest)
				if err != nil {
					t.Fatal(err)
				}

				defer func() { _ = session.Close() }()

				select {
				case <-session.CloseChan():
					t.Fatal("silence closed the session")
				case <-time.After(20 * time.Second):
				}
			})
		})
	}
}

func TestLateAcknowledgmentKeepsSession(t *testing.T) {
	t.Parallel()

	host, guest := sessions(t)
	expireFetch(t, host, guest)
	completeFetch(t, host, guest)
}

func expireFetch(t *testing.T, host, guest rpc.Session) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()

	var empty rpc.Request

	expired, err := guest.CallContext(ctx, "Fetch", empty)
	if err != nil || expired == nil {
		t.Fatalf("open first guest stream: %v", err)

		return
	}

	defer func() { _ = expired.Close() }()

	var timeout net.Error

	_, err = rpc.Read(expired)
	if !errors.As(err, &timeout) || !timeout.Timeout() {
		t.Fatalf("read from unacknowledged stream = %v, want timeout", err)
	}

	// Time out the old session-wide timer, then send the late ACK.
	<-time.After(800 * time.Millisecond)

	peer, err := host.Accept()
	if err != nil || peer == nil {
		t.Fatalf("accept first guest stream: %v", err)

		return
	}

	_ = peer.Close()
}

func completeFetch(t *testing.T, host, guest rpc.Session) {
	t.Helper()

	var empty rpc.Request

	stream, err := guest.CallContext(t.Context(), "Fetch", empty)
	if err != nil || stream == nil {
		t.Fatalf("open second guest stream: %v", err)

		return
	}

	defer func() { _ = stream.Close() }()

	// Git can wait for the host past the old one-second limit.
	<-time.After(1300 * time.Millisecond)

	peer, err := host.Accept()
	if err != nil || peer == nil {
		t.Fatalf("accept second guest stream: %v", err)

		return
	}

	defer func() { _ = peer.Close() }()

	request, err := rpc.Read(peer)
	if err != nil || request.Kind != "v1/Fetch" {
		t.Fatalf("host read %q, %v, want v1/Fetch", request.Kind, err)
	}

	err = rpc.Send(peer, rpc.Frame{Kind: doneReply, Data: nil, Offset: 0})
	if err != nil {
		t.Fatal(err)
	}

	reply, err := rpc.Read(stream)
	if err != nil || reply.Kind != doneReply {
		t.Fatalf("guest read %q, %v, want done", reply.Kind, err)
	}

	t.Log("Git Fetch completed after a 1.3 second host delay on the same session")
}

func TestCallContextCancelsBlockedOpen(t *testing.T) {
	t.Parallel()

	local, remote := net.Pipe()
	defer func() { _ = remote.Close() }()

	guest, err := rpc.New(local, true)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = guest.Close() }()

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	var empty rpc.Request

	_, err = guest.CallContext(ctx, "Fetch", empty)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("call with blocked open = %v, want deadline exceeded", err)
	}

	host, err := rpc.New(remote, false)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = host.Close() }()

	peer, err := host.Accept()
	if err != nil || peer == nil {
		t.Fatalf("accept expired guest stream: %v", err)

		return
	}

	defer func() { _ = peer.Close() }()

	_, err = rpc.Read(peer)
	if !errors.Is(err, io.EOF) {
		t.Fatalf("expired call sent a request or failed to close: %v", err)
	}
}
