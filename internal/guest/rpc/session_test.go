// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rpc_test

import (
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

// pausable is an end of a connection whose process can stop for a while.
type pausable struct {
	net.Conn

	paused sync.RWMutex
}

func (p *pausable) Read(data []byte) (int, error) {
	count, err := p.Conn.Read(data)

	p.paused.RLock()
	defer p.paused.RUnlock()

	return count, err //nolint:wrapcheck // The transport compares io.EOF itself.
}

func (p *pausable) Write(data []byte) (int, error) {
	p.paused.RLock()
	defer p.paused.RUnlock()

	return p.Conn.Write(data) //nolint:wrapcheck // As above.
}

// printing is a guest that answers a call with that many frames of output.
func printing(frames uint64) rpc.Handler {
	return func(stream net.Conn, _ string, _ rpc.Request) error {
		for offset := range frames {
			err := rpc.Send(stream, rpc.Frame{Kind: "stdout", Data: nil, Offset: offset})
			if err != nil {
				return errors.Join(err)
			}
		}

		return nil
	}
}

// A supervisor that pauses finds the guest's session open, gets the rest of a
// command's output, and gets the stream that the guest opened meanwhile.
func TestPausedSupervisor(t *testing.T) {
	t.Parallel()

	const frames = 100

	near, far := net.Pipe() // It holds nothing, so the guest's writes wait at once.
	conn := new(pausable)
	conn.Conn = near
	host, guest := connected(t, conn, far)

	go func() { _ = guest.Serve(printing(frames)) }()

	var empty rpc.Request

	output, err := host.Call("RunContainer", empty, time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	conn.paused.Lock()

	opened := make(chan error, 1)

	go func() {
		_, openErr := guest.Call("Fetch", empty, time.Minute)
		opened <- openErr
	}()

	// A keepalive would end the session after 10 seconds.
	time.Sleep(12 * time.Second)
	conn.paused.Unlock()

	for offset := range uint64(frames) {
		frame, readErr := rpc.Read(output)
		if readErr != nil || frame.Kind != "stdout" || frame.Offset != offset {
			t.Fatalf("frame %d: %q %q, %v", offset, frame.Kind, frame.Data, readErr)
		}
	}

	last, err := rpc.Read(output)
	if err != nil || last.Kind != doneReply || <-opened != nil || guest.IsClosed() {
		t.Fatal(last.Kind, err, "session closed:", guest.IsClosed())
	}
}

// Neither end closes the session when the other one answers nothing.
func TestSilentPeerKeepsSession(t *testing.T) {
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

// A stream that the host accepts late fails at most its own call. The next call
// waits as long, and completes.
func TestLateAcknowledgment(t *testing.T) {
	t.Parallel()

	const late = 1300 * time.Millisecond

	host, guest := sessions(t)

	var (
		empty   rpc.Request
		timeout net.Error
	)

	expired, err := guest.Call("Fetch", empty, late/2)
	if err != nil {
		t.Fatal(err)
	}

	_, err = rpc.Read(expired)
	if !errors.As(err, &timeout) || !timeout.Timeout() {
		t.Fatalf("read before the host accepts = %v, want a timeout", err)
	}

	time.Sleep(late / 2)
	answer(t, host)

	next, err := guest.Call("Fetch", empty, time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(late)
	answer(t, host)

	reply, err := rpc.Read(next)
	if err != nil || reply.Kind != doneReply {
		t.Fatalf("second call: %q, %v", reply.Kind, err)
	}
}

// answer accepts the next stream on host, and ends its call.
func answer(t *testing.T, host rpc.Session) {
	t.Helper()

	stream, err := host.Accept()
	if err != nil || stream == nil {
		t.Fatal(err)

		return
	}

	_, err = rpc.Read(stream)
	if err != nil {
		t.Fatal(err)
	}

	// The first caller has given up, so this can fail.
	_ = rpc.Send(stream, rpc.Frame{Kind: doneReply, Data: nil, Offset: 0})
}
