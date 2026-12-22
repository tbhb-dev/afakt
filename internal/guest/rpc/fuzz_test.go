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
	frameLimit  = 65536
	wireLimit   = 4 + frameLimit
	streamLimit = 4 * wireLimit
)

// endless repeats one byte for ever and counts what was taken.
type endless struct {
	value byte
	taken int
}

func (e *endless) Read(data []byte) (int, error) {
	for i := range data {
		data[i] = e.value
	}

	e.taken += len(data)

	return len(data), nil
}

// reencode checks that an accepted frame keeps its value when sent again.
func reencode(t *testing.T, frame rpc.Frame) {
	t.Helper()

	var wire bytes.Buffer

	err := rpc.Send(&wire, frame)
	// Send writes all three fields, so it can exceed a frame that omitted some.
	if errors.Is(err, rpc.ErrSize) {
		return
	}

	if err != nil {
		t.Fatal(err)
	}

	again, err := rpc.Read(&wire)
	if err != nil || again.Kind != frame.Kind || again.Offset != frame.Offset ||
		!bytes.Equal(again.Data, frame.Data) {
		t.Fatalf("sent %+v, read %+v: %v", frame, again, err)
	}
}

func FuzzRead(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		reader := bytes.NewReader(data)

		for {
			before := reader.Len()

			frame, err := rpc.Read(reader)
			if taken := before - reader.Len(); taken > wireLimit {
				t.Fatalf("one read took %d bytes", taken)
			}

			if err != nil {
				return
			}

			reencode(t, frame)
		}
	})
}

func TestReadEndlessStream(t *testing.T) {
	t.Parallel()

	huge := &endless{value: 0xff, taken: 0}

	_, err := rpc.Read(huge)
	if !errors.Is(err, rpc.ErrSize) || huge.taken != 4 {
		t.Fatalf("huge length: took %d bytes, %v", huge.taken, err)
	}

	source := &endless{value: 0, taken: 0}

	_, err = rpc.Read(io.MultiReader(bytes.NewReader([]byte{0, 1, 0, 0}), source))
	if err == nil || source.taken != frameLimit {
		t.Fatalf("endless payload: took %d bytes, %v", source.taken, err)
	}
}

// open sends data on a new stream, ends it and returns what the host replies.
func open(t *testing.T, guest rpc.Session, data []byte) []byte {
	t.Helper()

	conn, err := guest.Open()
	if err != nil || conn == nil {
		t.Fatal("open stream:", err)

		return nil
	}

	err = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if err != nil {
		t.Fatal(err)
	}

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

	host, err := rpc.New(left, false)
	if err != nil {
		f.Fatal(err)
	}

	guest, err := rpc.New(right, true)
	if err != nil {
		f.Fatal(err)
	}

	f.Cleanup(func() { _ = host.Close(); _ = guest.Close() })

	go func() { _ = host.Serve(func(net.Conn, string, rpc.Request) error { return nil }) }()

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > streamLimit {
			return
		}

		reply := bytes.NewReader(open(t, guest, data))
		if reply.Len() == 0 {
			return
		}

		frame, err := rpc.Read(reply)
		if err != nil || frame.Kind != "done" || reply.Len() != 0 {
			t.Fatalf("reply %+v with %d more bytes: %v", frame, reply.Len(), err)
		}
	})
}

// A guest that starts a request and never finishes it loses the stream. yamux
// pools its timers between sessions, so this can't run on virtual time.
func TestUnfinishedRequest(t *testing.T) {
	t.Parallel()

	host, guest := sessions(t)

	go func() {
		_ = host.Serve(func(net.Conn, string, rpc.Request) error {
			t.Error("dispatched an unfinished request")

			return nil
		})
	}()

	conn, err := guest.Open()
	if err != nil || conn == nil {
		t.Fatal("open stream:", err)

		return
	}

	defer func() { _ = conn.Close() }()

	start := time.Now()

	err = conn.SetDeadline(start.Add(5 * time.Second))
	if err != nil {
		t.Fatal(err)
	}

	_, err = conn.Write([]byte{0, 1, 0, 0, 10})
	if err != nil {
		t.Fatal(err)
	}

	_, err = rpc.Read(conn)
	if !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}

	if elapsed := time.Since(start); elapsed < time.Second || elapsed > 2*time.Second {
		t.Fatal(elapsed)
	}
}
