// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
)

// upstream is the host's end of a tunnel's other side. Its far end reads what
// the guest sent from in, and writes the answer to out.
type upstream struct {
	net.Conn // what the far end wrote

	send    net.Conn
	in, out net.Conn // the far end
	name    string
	port    uint16

	gone     chan struct{}             // closed once the host closes this side
	deadline atomic.Pointer[time.Time] // the last write deadline
}

//nolint:wrapcheck // a fake
func (u *upstream) Write(p []byte) (int, error) { return u.send.Write(p) }

//nolint:wrapcheck // a fake
func (u *upstream) CloseWrite() error { return u.send.Close() }

//nolint:wrapcheck // a fake
func (u *upstream) SetWriteDeadline(t time.Time) error {
	u.deadline.Store(&t)

	return u.send.SetWriteDeadline(t)
}

func (u *upstream) Close() error {
	defer close(u.gone)

	_ = u.send.Close()

	return u.Conn.Close() //nolint:wrapcheck // fake
}

//nolint:ireturn // a Dial returns the interface
func (w *workload) connectTo(_ context.Context, name string, port uint16) (guestconn.Conn, error) {
	if name == "down.test" {
		return nil, errors.New("down") //nolint:err113 // only its being there matters
	}

	read, out := net.Pipe()
	send, in := net.Pipe()

	other := &upstream{ //nolint:exhaustruct_v5 // no deadline yet
		Conn: read, send: send, in: in, out: out, name: name, port: port, gone: make(chan struct{}),
	}
	w.upstream <- other

	if own, ok := strings.CutSuffix(name, ".limit"); ok {
		limit, err := time.ParseDuration(own)

		return limited{other, limit}, err //nolint:wrapcheck // a fake
	}

	return other, nil
}

// limited is another side with its own limit of a write.
type limited struct {
	*upstream

	limit time.Duration
}

func (l limited) WriteTimeout() time.Duration { return l.limit }

// tunnel is the guest's end of one CONNECT.
type tunnel struct {
	status int
	up     *io.PipeWriter
	down   io.ReadCloser
}

// refusal is all that the guest gets from the host: a status, and no text. The
// error of Dial could tell it which names exist.
func (t tunnel) refusal() string {
	text, _ := io.ReadAll(t.down)

	return fmt.Sprint(t.status, string(text))
}

func open(ctx context.Context, t *testing.T, conn *http.ClientConn, authority string) tunnel {
	t.Helper()

	body, upload := io.Pipe()

	request, err := http.NewRequestWithContext(ctx, http.MethodConnect, "http://host", body)
	if err != nil || request == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	request.Host = authority

	response, err := conn.RoundTrip(request)
	if err != nil {
		return tunnel{up: upload} //nolint:exhaustruct_v5 // no response
	}

	t.Cleanup(func() { _, _ = upload.Close(), response.Body.Close() })

	return tunnel{response.StatusCode, upload, response.Body}
}

// tunnel opens a tunnel, and returns it with its other side.
func (w *workload) tunnel(t *testing.T, conn *http.ClientConn) (tunnel, *upstream) {
	t.Helper()

	return open(t.Context(), t, conn, "a.test:1"), <-w.upstream
}

// closed reports whether the host has closed its end of a tunnel's other side.
func closed(other *upstream) bool {
	synctest.Wait()

	_ = other.in.SetReadDeadline(time.Now().Add(time.Nanosecond))
	_, err := io.Copy(io.Discard, other.in)

	return err == nil // a pipe that the host left open times out
}

// 100 MB goes to the other side, which sends each byte back.
//
//nolint:paralleltest,thelper // bubble runs the test in parallel
func TestConnectMovesBytes(t *testing.T) {
	bubble(func(t *testing.T) {
		const size = 100 << 20

		machine := start(t)
		tunnel, other := machine.tunnel(t, machine.session(t, "1"))
		source := func() io.Reader { return io.LimitReader(rand.NewChaCha8([32]byte{}), size) }

		go func() {
			_, _ = io.Copy(other.out, other.in) // ends with CloseWrite
			_ = other.out.Close()
		}()
		go func() {
			_, _ = io.Copy(tunnel.up, source())
			_ = tunnel.up.Close()
		}()

		want, got := sha256.New(), sha256.New()
		_, _ = io.Copy(want, source())

		n, err := io.Copy(got, tunnel.down)
		if err != nil || n != size || !bytes.Equal(got.Sum(nil), want.Sum(nil)) {
			t.Errorf("%d bytes came back: %v", n, err)
		}
	})(t)
}

// gone reports whether the host has closed the other side, without moving the
// time.
func gone(other *upstream) bool {
	synctest.Wait()

	select {
	case <-other.gone:
		return true
	default:
		return false
	}
}

// exchange sends a few bytes each way.
func exchange(t *testing.T, tunnel tunnel, other *upstream) {
	t.Helper()

	go func() { _, _ = other.out.Write([]byte("on")) }()
	go func() { _, _ = tunnel.up.Write([]byte("up")) }()

	_, down := io.ReadFull(tunnel.down, make([]byte, 2))
	_, up := io.ReadFull(other.in, make([]byte, 2))

	if down != nil || up != nil {
		t.Errorf("the tunnel broke: %v, %v", down, up)
	}
}

// full checks that exactly 64 tunnels can be opened.
func full(t *testing.T, conn *http.ClientConn) {
	t.Helper()

	for range 64 {
		if got := open(t.Context(), t, conn, "a:1").status; got != http.StatusOK {
			t.Fatalf("a slot isn't free: %d", got)
		}
	}

	if got := open(t.Context(), t, conn, "a:1").status; got != http.StatusServiceUnavailable {
		t.Errorf("65th tunnel: %d", got)
	}
}

// atLimit lets two tunnels with this limit stop, beside one that goes on.
//
//nolint:cyclop,thelper // the test itself, with one branch for each claim
func atLimit(t *testing.T, authority string, limit time.Duration) {
	machine := start(t)
	conn := machine.session(t, "1")
	// The guest never reads the first, and the other side of the second never
	// reads.
	unread, first := open(t.Context(), t, conn, authority), <-machine.upstream
	blocked, second := open(t.Context(), t, conn, authority), <-machine.upstream
	fine, third := open(t.Context(), t, conn, authority), <-machine.upstream
	began := time.Now()

	go func() { _, _ = first.out.Write(make([]byte, 1<<20)) }()
	go func() { _, _ = blocked.up.Write(make([]byte, 1<<20)) }()

	time.Sleep(limit - time.Nanosecond)

	if gone(first) || gone(second) {
		t.Error("reset before the limit")
	}

	exchange(t, fine, third)

	if hello(t, conn, `{}`) != http.StatusConflict || time.Since(began) != limit-time.Nanosecond {
		t.Error("another stream was held up")
	}

	time.Sleep(time.Nanosecond)

	if !gone(first) || !gone(second) || gone(third) || conn.Err() != nil {
		t.Error("want the two stalled tunnels closed at the limit, and only them")
	}

	_, one := io.Copy(io.Discard, unread.down)
	_, two := io.Copy(io.Discard, blocked.down)

	if one == nil || two == nil {
		t.Error("a stalled tunnel ended without a reset")
	}

	time.Sleep(time.Hour) // a finished write leaves no deadline behind

	exchange(t, fine, third)
	synctest.Wait()

	if at := third.deadline.Load(); at == nil || !at.IsZero() {
		t.Errorf("the other side kept the deadline %v", at)
	}

	_ = third.out.Close()

	synctest.Wait()
	full(t, conn)
}

// A write that never finishes resets its tunnel at the limit, and not before.
//
//nolint:paralleltest // bubble runs each in parallel
func TestStalledTunnels(t *testing.T) {
	t.Parallel()

	for authority, limit := range map[string]time.Duration{
		"a.test:1": 2 * time.Minute, "3s.limit:1": 3 * time.Second, "0s.limit:1": 2 * time.Minute,
		"-1s.limit:1": 2 * time.Minute, "1h.limit:1": 5 * time.Minute,
	} {
		t.Run(authority, bubble(func(t *testing.T) { //nolint:thelper // the test itself
			atLimit(t, authority, limit)
		}))
	}
}

// A reader that pauses for ten seconds loses nothing, in either direction.
//
//nolint:paralleltest,thelper // bubble runs the test in parallel
func TestPausedTransfers(t *testing.T) {
	bubble(func(t *testing.T) {
		machine := start(t)
		conn := machine.session(t, "1")
		data, got := make([]byte, 1<<20), make([]byte, 1<<18)
		_, _ = rand.NewChaCha8([32]byte{}).Read(data)

		for _, upload := range []bool{false, true} {
			tunnel, other := machine.tunnel(t, conn)

			var (
				source io.WriteCloser = other.out
				sink   io.Reader      = tunnel.down
			)

			if upload {
				source, sink = tunnel.up, other.in
			}

			written := make(chan error, 1)

			go func() {
				_, err := source.Write(data)
				written <- errors.Join(err, source.Close())
			}()

			_, first := io.ReadFull(sink, got)

			time.Sleep(10 * time.Second)
			synctest.Wait()

			if len(written) != 0 {
				t.Errorf("upload %t: the writer wasn't blocked", upload)
			}

			rest, err := io.ReadAll(sink)

			err = errors.Join(first, err, <-written)
			if err != nil || !bytes.Equal(append(bytes.Clone(got), rest...), data) {
				t.Errorf("upload %t: %d bytes: %v", upload, len(got)+len(rest), err)
			}
		}
	})(t)
}

//nolint:paralleltest,thelper // bubble runs the test in parallel
func TestTunnelTargetsAndLimit(t *testing.T) {
	bubble(func(t *testing.T) {
		machine := start(t)
		conn := machine.session(t, "1")

		for authority, want := range map[string]int{
			"down.test:1": http.StatusBadGateway, "a": http.StatusBadRequest, "a:0": http.StatusBadRequest,
			"a:65536": http.StatusBadRequest, "a$b:1": http.StatusBadRequest, "[::1%25en0]:1": http.StatusBadRequest,
			strings.Repeat("a", 254) + ":1": http.StatusBadRequest,
		} {
			if got := open(t.Context(), t, conn, authority).refusal(); got != strconv.Itoa(want) {
				t.Errorf("%s: %q, want %d", authority, got, want)
			}
		}

		broken := open(t.Context(), t, conn, "[::1]:8080")
		first := <-machine.upstream

		for range 63 {
			open(t.Context(), t, conn, "Model.TEST.:443")
		}

		second := <-machine.upstream
		if first.name != "::1" || first.port != 8080 || second.name != "Model.TEST." {
			t.Errorf("dialed %q %d and %q", first.name, first.port, second.name)
		}

		if got := open(t.Context(), t, conn, "a:1").status; got != http.StatusServiceUnavailable {
			t.Errorf("65th tunnel: %d", got)
		}

		_ = first.Conn.Close() // the other side breaks off in the middle
		_, err := io.Copy(io.Discard, broken.down)

		synctest.Wait()

		if got := open(t.Context(), t, conn, "a:1").status; err == nil || got != http.StatusOK {
			t.Errorf("after a broken tunnel: %v, %d", err, got)
		}
	})(t)
}

// A guest that ends its sending side without canceling the stream against a
// silent upstream frees its slot at the write limit, and reads an error rather
// than a clean EOF.
//
//nolint:paralleltest,thelper // bubble runs the test in parallel
func TestAbandonedTunnels(t *testing.T) {
	bubble(func(t *testing.T) {
		machine := start(t)
		conn := machine.session(t, "1")
		tunnels, others := make([]tunnel, 64), make([]*upstream, 64)

		for i := range tunnels {
			tunnels[i], others[i] = machine.tunnel(t, conn)
			_ = tunnels[i].up.Close()
		}

		time.Sleep(2*time.Minute - time.Nanosecond)

		if countGone(others) != 0 ||
			open(t.Context(), t, conn, "a:1").status != http.StatusServiceUnavailable {
			t.Fatal("slot freed before the limit")
		}

		time.Sleep(time.Nanosecond)

		if countGone(others) != len(others) {
			t.Fatal("abandoned tunnel stayed open after the limit")
		}

		for _, tun := range tunnels {
			_, err := io.Copy(io.Discard, tun.down)
			if err == nil {
				t.Error("abandoned tunnel ended without an error")
			}
		}

		if got := open(t.Context(), t, conn, "a:1").status; got != http.StatusOK {
			t.Fatalf("65th tunnel after limit: %d", got)
		}
	})(t)
}

func countGone(others []*upstream) int {
	count := 0

	for _, other := range others {
		if gone(other) {
			count++
		}
	}

	return count
}

// A half-closed tunnel keeps waiting while the upstream sends data within the
// write limit on each gap.
//
//nolint:paralleltest,thelper // bubble runs the test in parallel
func TestHalfClosedTunnelWaitsForAnswer(t *testing.T) {
	bubble(func(t *testing.T) {
		machine := start(t)
		tun, other := machine.tunnel(t, machine.session(t, "1"))
		_ = tun.up.Close()

		go func() {
			for _, chunk := range []string{"ok", "!"} {
				time.Sleep(2*time.Minute - time.Nanosecond)

				_, _ = other.out.Write([]byte(chunk))
			}

			_ = other.out.Close()
		}()

		got, err := io.ReadAll(tun.down)
		if err != nil || string(got) != "ok!" {
			t.Fatalf("got %q, %v", got, err)
		}
	})(t)
}

// Taken tunnel slots never exceed 64 and return to 0 after every program closes
// and the write limit passes, in any order of closes.
//
//nolint:cyclop,funlen,gocognit // single property loop
func TestTunnelSlotsProperty(t *testing.T) {
	t.Parallel()

	type slotEntry struct {
		tun    tunnel
		other  *upstream
		cancel context.CancelFunc
	}

	taken := func(entries []slotEntry) int {
		synctest.Wait()

		count := 0

		for _, entry := range entries {
			if !gone(entry.other) {
				count++
			}
		}

		return count
	}

	rapid.Check(t, func(run *rapid.T) {
		kinds := rapid.SliceOfN(rapid.IntRange(0, 5), 1, 80).Draw(run, "kinds")
		idxs := rapid.SliceOfN(rapid.IntRange(0, 69), len(kinds), len(kinds)).Draw(run, "idxs")
		longs := rapid.SliceOfN(rapid.Bool(), len(kinds), len(kinds)).Draw(run, "longs")

		synctest.Test(t, func(t *testing.T) {
			machine := start(t)
			conn := machine.session(t, "1")

			var entries []slotEntry

			for pos, kind := range kinds {
				switch {
				case kind == 0:
					full := taken(entries) == 64
					ctx, cancel := context.WithCancel(t.Context())
					tun := open(ctx, t, conn, "a:1")

					if full || tun.status != http.StatusOK {
						cancel()

						if full && tun.status != http.StatusServiceUnavailable {
							t.Fatalf("at 64: got %d", tun.status)
						}

						if !full {
							t.Fatalf("below 64: got %d", tun.status)
						}
					} else {
						go func() { _, _ = io.Copy(io.Discard, tun.down) }()

						entries = append(entries, slotEntry{tun, <-machine.upstream, cancel})
					}
				case kind == 5:
					waits := map[bool]time.Duration{false: time.Second, true: 2 * time.Minute}
					time.Sleep(waits[longs[pos]])
				case len(entries) > 0:
					entry := entries[idxs[pos]%len(entries)]

					switch kind {
					case 1:
						_ = entry.tun.up.Close()
					case 2:
						entry.cancel()
					case 3:
						go func() { _, _ = entry.other.out.Write([]byte("x")) }()
					case 4:
						_ = entry.other.out.Close()
					}
				}

				if count := taken(entries); count > 64 {
					t.Fatalf("taken %d > 64", count)
				}
			}

			for _, entry := range entries {
				_ = entry.tun.up.Close()
			}

			time.Sleep(2 * time.Minute)

			if count := taken(entries); count != 0 {
				t.Fatalf("still open: %d", count)
			}

			for _, entry := range entries {
				entry.cancel()
			}
		})
	})
}

// Both sides close at once, many times over.
//
//nolint:paralleltest,thelper // bubble runs the test in parallel
func TestBothSidesClose(t *testing.T) {
	bubble(func(t *testing.T) {
		machine := start(t)
		conn := machine.session(t, "1")

		for range 500 { // as many as the guard lets start at once
			tunnel, other := machine.tunnel(t, conn)

			go func() { _ = other.out.Close() }()
			go func() { _ = tunnel.up.Close() }()

			_, _ = io.Copy(io.Discard, tunnel.down)
			_ = tunnel.down.Close()

			if !closed(other) || conn.Err() != nil {
				t.Fatalf("a tunnel left its other side open: %v", conn.Err())
			}
		}
	})(t)
}

//nolint:paralleltest,thelper // bubble runs the test in parallel
func TestEndReasons(t *testing.T) {
	bubble(func(t *testing.T) {
		machine := start(t)
		expect := func(want error) {
			t.Helper()

			if !errors.Is(<-machine.ended, want) {
				t.Errorf("didn't end with %v", want)
			}
		}

		// A guest that opens and drops tunnels without a pause ends its own
		// session, and leaves nothing open.
		churn := machine.session(t, "1")
		for i := 0; churn.Err() == nil && i < 1000; i++ {
			ctx, cancel := context.WithCancel(t.Context())
			open(ctx, t, churn, "a:1")
			cancel()
			synctest.Wait()
		}

		expect(guestconn.ErrLimit)

		for range len(machine.upstream) {
			if !closed(<-machine.upstream) {
				t.Error("a tunnel's other side is open")
			}
		}

		_ = machine.dial().Close()

		expect(io.EOF) // during the handshake

		_ = machine.connect(t)

		expect(guestconn.ErrNoHello)

		send(t, machine.session(t, "2"), http.MethodPost, "http://host/nothing", http.NoBody)

		expect(guestconn.ErrStream)

		_ = machine.session(t, "3").Close()

		expect(guestconn.ErrLost)

		_ = machine.session(t, "4")
		last := machine.session(t, "5")

		expect(guestconn.ErrSuperseded)

		// The listener closes while a session and its tunnel live.
		_, other := machine.tunnel(t, last)
		_ = machine.listener.Close()

		if machine.stop() != nil || !closed(other) {
			t.Error("Serve failed, or left the tunnel's other side open")
		}

		expect(guestconn.ErrStopped)
	})(t)
}
