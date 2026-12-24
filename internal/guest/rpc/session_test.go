// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rpc_test

import (
	"errors"
	"net"
	"sync"
	"testing"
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
