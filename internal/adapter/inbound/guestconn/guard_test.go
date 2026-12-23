// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
)

const (
	data, headers, reset, settings, ping, windowUpdate, continuation = 0, 1, 3, 4, 6, 8, 9

	endStream, endHeaders, padded = 0x1, 0x4, 0x8

	counted = "4096 counted"
	preface = "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"
)

func frame(kind, flags byte, stream uint32, payload []byte) []byte {
	//nolint:gosec // a test's frames are small
	size := binary.BigEndian.AppendUint32(nil, uint32(len(payload)))
	id := binary.BigEndian.AppendUint32(nil, stream)

	return slices.Concat(size[1:], []byte{kind, flags}, id, payload)
}

func repeat(n int, f []byte) []byte { return bytes.Repeat(f, n) }

// request opens a stream with POST http://a/.
func request(flags byte, stream uint32) []byte {
	return frame(headers, flags, stream, []byte{0x83, 0x86, 0x84, 0x41, 0x01, 'a'})
}

// each returns the frames for n new streams.
func each(n uint32, frames func(stream uint32) []byte) []byte {
	b := []byte{} //nolint:prealloc // the frames differ in size
	for i := range n {
		b = append(b, frames(2*i+1)...)
	}

	return b
}

// host serves HTTP/2 behind a Guard.
type host struct {
	net.Listener

	guard atomic.Pointer[guestconn.Guard] // of the newest connection
}

func (h *host) Accept() (net.Conn, error) {
	conn, err := h.Listener.Accept()
	if err != nil {
		return nil, err //nolint:wrapcheck // a Listener passes its errors through unchanged
	}

	guard := guestconn.NewGuard(conn)
	h.guard.Store(guard)

	return guard, nil
}

func (h *host) err() error {
	return h.guard.Load().Err() //nolint:wrapcheck // the test looks at the guard's own error
}

func h2c() *http.Protocols {
	p := new(http.Protocols)
	p.SetUnencryptedHTTP2(true)

	return p
}

func serve(t *testing.T, handler http.HandlerFunc) *host {
	t.Helper()

	l, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	return serveOn(t, l, handler)
}

func serveOn(t *testing.T, l net.Listener, handler http.HandlerFunc) *host {
	t.Helper()

	served := &host{Listener: l} //nolint:exhaustruct_v5 // no guard yet

	//nolint:exhaustruct_v5 // the fields that matter
	server := &http.Server{
		Handler: handler, Protocols: h2c(), ReadHeaderTimeout: time.Minute,
		HTTP2: &http.HTTP2Config{ //nolint:exhaustruct_v5 // the planned limits
			MaxConcurrentStreams: 144, MaxReadFrameSize: 16 << 10,
			MaxReceiveBufferPerStream: 64 << 10, MaxReceiveBufferPerConnection: 9 << 20,
		},
	}
	go func() { _ = server.Serve(served) }()

	t.Cleanup(func() { _ = server.Close() })

	return served
}

// stall answers no request.
func stall(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }

func TestRawGuests(t *testing.T) {
	t.Parallel()

	open, started := request(endHeaders, 1), request(0, 1)
	pings := repeat(100, frame(ping, 0, 0, make([]byte, 8)))
	cancel := frame(reset, 0, 1, []byte{0, 0, 0, 8})
	// A guest that ends with this trips on it only if nothing before it did.
	oversized := frame(data, 0, 1, make([]byte, 16<<10+1))

	const later = "frame of 16385 bytes"
	//nolint:paralleltest,thelper // bubble runs each test in parallel
	for name, raw := range map[string]struct {
		send []byte
		want string
	}{
		"rapid reset": {each(100, func(s uint32) []byte {
			return append(request(endHeaders, s), frame(reset, 0, s, []byte{0, 0, 0, 8})...)
		}), "64 RST_STREAM"},
		"stream starts": {each(600, func(s uint32) []byte { return request(endHeaders|endStream, s) }), "512 HEADERS"},
		"empty DATA":    {append(open, repeat(5000, frame(data, 0, 1, nil))...), counted},
		"DATA of only padding": {
			append(open, repeat(5000, frame(data, padded, 1, []byte{4, 0, 0, 0, 0}))...), counted,
		},
		"window updates":      {repeat(5000, frame(windowUpdate, 0, 0, []byte{0, 0, 0, 1})), counted},
		"settings":            {repeat(100, frame(settings, 0, 0, nil)), "16 SETTINGS"},
		"pings":               {pings, "32 PING"},
		"pings after a reset": {append(cancel, pings...), "32 PING"},
		"endless header":      {append(started, repeat(100, frame(continuation, 0, 1, nil))...), "8 header block"},
		"huge header": {
			append(started, repeat(3, frame(continuation, 0, 1, make([]byte, 16<<10)))...), "header block over",
		},
		"300 streams at once": {
			append(each(300, func(s uint32) []byte { return request(endHeaders, s) }), oversized...), later,
		},
		"a PING on each reset": {append(repeat(40, slices.Concat(cancel, pings[:17])), oversized...), later},
	} {
		t.Run(name, bubble(func(t *testing.T) {
			// In memory, because macOS can leave the client of a loopback TCP
			// connection open after the host has closed it.
			listener := newMemory()
			served := serveOn(t, listener, stall)

			conn, accepted := net.Pipe()
			listener.conns <- accepted

			defer func() { _ = conn.Close() }()

			// The read below reports a failure.
			_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
			// The host can close before it has read everything.
			go func() { _, _ = conn.Write(slices.Concat([]byte(preface), frame(settings, 0, 0, nil), raw.send)) }()

			_, err := io.Copy(io.Discard, conn)

			var timeout net.Error
			if errors.As(err, &timeout) && timeout.Timeout() {
				t.Fatal("the connection stayed open")
			}

			got := served.err()
			if !errors.Is(got, guestconn.ErrLimit) || !strings.Contains(got.Error(), raw.want) {
				t.Fatalf("Err() = %v, want a limit about %q", got, raw.want)
			}
		}))
	}
}

// bubble runs a test in parallel on a clock that stands still while bytes
// move, however loaded the machine is. So all frames fall in one window of the
// guard's limits.
func bubble(test func(*testing.T)) func(*testing.T) {
	return func(t *testing.T) {
		t.Helper()
		t.Parallel()
		synctest.Test(t, test)
	}
}

// buffer is a connection whose guest has already sent everything.
type buffer struct {
	net.Conn

	r io.Reader
}

//nolint:wrapcheck // passes io.EOF on
func (b buffer) Read(p []byte) (int, error) { return b.r.Read(p) }
func (buffer) Write(p []byte) (int, error)  { return len(p), nil }
func (buffer) Close() error                 { return nil }

// Each 2 KiB that the host sends lets the guest send one more window update,
// up to a connection window. The frames arrive one byte at a time.
//
//nolint:paralleltest // bubble runs the test in parallel
func TestWindowUpdatesFollowWhatTheHostSent(t *testing.T) { bubble(windowUpdates)(t) }

//nolint:thelper // the body of the test above
func windowUpdates(t *testing.T) {
	update := frame(windowUpdate, 0, 0, []byte{0, 0, 0, 1})
	for sent, paid := range map[int]int{2047: 0, 1 << 20: 512, 64 << 20: 4608} {
		updates := append([]byte(preface), repeat(5000+paid, update)...)
		//nolint:exhaustruct_v5 // a fake
		conn := buffer{r: iotest.OneByteReader(bytes.NewReader(updates))}
		guard := guestconn.NewGuard(conn)

		_, _ = guard.Write(make([]byte, sent)) // the fake takes everything

		got, err := io.ReadAll(guard)

		n := (len(got) - len(preface)) / len(update)
		if !errors.Is(err, guestconn.ErrLimit) || n != 4096+paid {
			t.Errorf("after %d bytes sent: %d updates passed, %v; want %d", sent, n, err, 4096+paid)
		}
	}
}

func TestLimitsArePerSecond(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		conn := &buffer{} //nolint:exhaustruct_v5 // a fake
		guard := guestconn.NewGuard(conn)
		send := []byte(preface)
		pings := repeat(32, frame(ping, 0, 0, make([]byte, 8)))

		for range 3 {
			conn.r = bytes.NewReader(append(send, pings...))
			send = nil

			_, err := io.Copy(io.Discard, guard)
			if err != nil {
				t.Fatal(err)
			}

			time.Sleep(time.Second)
		}
	})
}

// Go's HTTP/2 client passes with much data in each direction. For a download,
// its window updates reach the guard.
func TestHonestLoadPasses(t *testing.T) {
	t.Parallel()

	bulk := make([]byte, 32<<20)
	served := serve(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if r.URL.Path == "/download" {
			_, _ = w.Write(bulk)
		}
	})
	transport := &http.Transport{Protocols: h2c()} //nolint:exhaustruct_v5 // the rest is unused

	//nolint:exhaustruct_v5 // as above
	client := &http.Client{Transport: transport, Timeout: time.Minute}

	for path, body := range map[string][]byte{"/upload": bulk, "/download": nil} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
			"http://"+served.Addr().String()+path, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}

		resp, err := client.Do(req)
		if err != nil || resp == nil {
			t.Fatalf("%s: %v (guard: %v)", path, err, served.err())

			return // for nilaway, which doesn't see that Fatalf ends the test
		}

		_, err = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()

		if err != nil {
			t.Fatalf("%s: %v (guard: %v)", path, err, served.err())
		}
	}
}
