// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rpc_test

import (
	"bytes"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

const (
	wireLimit = 4 + 65536
	doneReply = "done" // The kind of the reply to a call that succeeded.
)

func FuzzRead(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		reader := bytes.NewReader(data)

		for {
			before := reader.Len()
			_, err := rpc.Read(reader)

			if taken := before - reader.Len(); taken > wireLimit {
				t.Fatalf("one read took %d bytes", taken)
			}

			if err != nil {
				return
			}
		}
	})
}

// open sends data on a new stream, ends it and returns what the host replies.
func open(t *testing.T, guest rpc.Session, data []byte) []byte {
	t.Helper()

	conn, err := guest.Open()
	if err != nil || conn == nil {
		t.Fatal("open stream:", err)

		return nil
	}

	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	// The host may close the stream before it has taken all of a damaged request.
	_, _ = conn.Write(data)
	_ = conn.Close()

	reply, err := io.ReadAll(conn)

	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		t.Fatal("host left the stream open")
	}

	return reply
}

// FuzzServeStream covers the opening request that a guest sends to the host.
func FuzzServeStream(f *testing.F) {
	left, right := net.Pipe()
	host, hostErr := rpc.New(left, false)
	guest, guestErr := rpc.New(right, true)

	err := errors.Join(hostErr, guestErr)
	if err != nil {
		f.Fatal(err)
	}

	f.Cleanup(func() { _ = host.Close(); _ = guest.Close() })

	go func() { _ = host.Serve(func(net.Conn, string, rpc.Request) error { return nil }) }()

	f.Fuzz(func(t *testing.T, data []byte) {
		// A larger request fills the stream's window and only waits there.
		if len(data) > 4*wireLimit {
			return
		}

		reply := bytes.NewReader(open(t, guest, data))
		if reply.Len() == 0 {
			return
		}

		frame, err := rpc.Read(reply)
		if err != nil || frame.Kind != doneReply || reply.Len() != 0 {
			t.Fatalf("reply %+v with %d more bytes: %v", frame, reply.Len(), err)
		}
	})
}
