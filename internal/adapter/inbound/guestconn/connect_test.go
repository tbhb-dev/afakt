// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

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
}

func (u *upstream) Write(p []byte) (int, error)        { return u.send.Write(p) }
func (u *upstream) CloseWrite() error                  { return u.send.Close() }
func (u *upstream) SetWriteDeadline(t time.Time) error { return u.send.SetWriteDeadline(t) }

func (u *upstream) Close() error {
	_ = u.send.Close()

	return u.Conn.Close()
}

func (w *workload) connectTo(_ context.Context, name string, port uint16) (guestconn.Conn, error) {
	if name == "down.test" {
		return nil, errors.New("down")
	}

	read, out := net.Pipe()
	send, in := net.Pipe()
	other := &upstream{Conn: read, send: send, in: in, out: out, name: name, port: port}
	w.upstream <- other

	return other, nil
}

// tunnel is the guest's end of one CONNECT.
type tunnel struct {
	status int
	up     *io.PipeWriter
	down   io.ReadCloser
}

func open(ctx context.Context, t *testing.T, conn *http.ClientConn, authority string) tunnel {
	t.Helper()

	body, up := io.Pipe()

	request, err := http.NewRequestWithContext(ctx, http.MethodConnect, "http://host", body)
	if err != nil || request == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	request.Host = authority

	response, err := conn.RoundTrip(request)
	if err != nil {
		return tunnel{up: up}
	}

	t.Cleanup(func() { _, _ = up.Close(), response.Body.Close() })

	return tunnel{response.StatusCode, up, response.Body}
}

// closed reports whether the host has closed its end of a tunnel's other side.
func closed(other *upstream) bool {
	synctest.Wait()

	_ = other.in.SetReadDeadline(time.Now().Add(time.Nanosecond))
	_, err := io.Copy(io.Discard, other.in)

	return err == nil // a pipe that the host left open times out
}

func TestConnectMovesBytes(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		const size = 100 << 20

		machine := start(t)
		tunnel := open(t.Context(), t, machine.session(t, "1"), "model.test:443")
		other := <-machine.upstream
		source := func(seed byte) io.Reader { return io.LimitReader(rand.NewChaCha8([32]byte{seed}), size) }
		received := make(chan []byte, 1)

		go func() {
			_, _ = io.Copy(tunnel.up, source(1))
			_ = tunnel.up.Close()
		}()
		go func() {
			answered := make(chan struct{})

			go func() {
				_, _ = io.Copy(other.out, source(2))
				close(answered)
			}()

			got := sha256.New()
			_, _ = io.Copy(got, other.in) // ends with CloseWrite
			// The answer ends only once the upload has arrived.
			<-answered
			received <- got.Sum(nil)
			_ = other.out.Close()
		}()

		sent, want, got := sha256.New(), sha256.New(), sha256.New()
		_, _ = io.Copy(sent, source(1))
		_, _ = io.Copy(want, source(2))

		n, err := io.Copy(got, tunnel.down)
		if err != nil || n != size || !bytes.Equal(got.Sum(nil), want.Sum(nil)) {
			t.Errorf("download of %d bytes: %v", n, err)
		}

		if !bytes.Equal(<-received, sent.Sum(nil)) {
			t.Error("the upload arrived changed")
		}
	})
}

func TestStalledTunnels(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		machine := start(t)
		conn := machine.session(t, "1")
		// The guest never reads the first, and the other side of the second
		// never reads.
		unread := open(t.Context(), t, conn, "a.test:1")
		first := <-machine.upstream
		blocked := open(t.Context(), t, conn, "b.test:1")
		second := <-machine.upstream
		fine := open(t.Context(), t, conn, "c.test:1")
		third := <-machine.upstream
		began := time.Now()

		go func() { _, _ = first.out.Write(make([]byte, 1<<20)) }()
		go func() { _, _ = blocked.up.Write(make([]byte, 1<<20)) }()
		go func() { _, _ = third.out.Write([]byte("on")) }()

		got := make([]byte, 2)

		_, err := io.ReadFull(fine.down, got)
		if err != nil || hello(t, conn, `{"session_seq":1}`) != http.StatusConflict || time.Since(began) != 0 {
			t.Errorf("another stream was held up: %v after %v", err, time.Since(began))
		}

		time.Sleep(2 * time.Second)

		if !closed(first) || !closed(second) || closed(third) {
			t.Error("want the two stalled tunnels closed, and only them")
		}

		for _, stalled := range []tunnel{unread, blocked} {
			_, err = io.Copy(io.Discard, stalled.down)
			if err == nil {
				t.Error("a stalled tunnel ended without a reset")
			}
		}

		// An idle tunnel outlasts the deadline of a write.
		time.Sleep(time.Hour)

		if closed(third) || conn.Err() != nil {
			t.Error("an idle tunnel closed")
		}
	})
}

func TestTunnelTargetsAndLimit(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		machine := start(t)
		conn := machine.session(t, "1")

		for authority, want := range map[string]int{
			"down.test:443": http.StatusBadGateway, "a.test": http.StatusBadRequest,
			"a.test:0": http.StatusBadRequest, "a.test:65536": http.StatusBadRequest,
			"a$b:1": http.StatusBadRequest, "[fe80::1%25en0]:1": http.StatusBadRequest,
			string(bytes.Repeat([]byte("a"), 254)) + ":1": http.StatusBadRequest,
		} {
			if got := open(t.Context(), t, conn, authority).status; got != want {
				t.Errorf("%s: %d, want %d", authority, got, want)
			}
		}

		tunnels := []tunnel{open(t.Context(), t, conn, "[::1]:8080")}
		first := <-machine.upstream

		if first.name != "::1" || first.port != 8080 {
			t.Errorf("dialed %q %d", first.name, first.port)
		}

		for i := range 63 {
			tunnels = append(tunnels, open(t.Context(), t, conn, "Model.TEST.:"+strconv.Itoa(i+1)))
		}

		if got := (<-machine.upstream).name; got != "Model.TEST." {
			t.Errorf("dialed %q", got)
		}

		if got := open(t.Context(), t, conn, "a.test:1").status; got != http.StatusServiceUnavailable {
			t.Errorf("65th tunnel: %d", got)
		}

		// The other side breaks off in the middle, so the guest gets a reset.
		_ = first.Conn.Close()

		_, err := io.Copy(io.Discard, tunnels[0].down)
		synctest.Wait()

		if got := open(t.Context(), t, conn, "a.test:1").status; err == nil || got != http.StatusOK {
			t.Errorf("after a broken tunnel: %v, %d", err, got)
		}
	})
}

// Both sides close at once, many times over.
func TestBothSidesClose(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		machine := start(t)
		conn := machine.session(t, "1")

		for i := range 2000 {
			if i%400 == 0 {
				time.Sleep(time.Second) // within the guard's limits
			}

			tunnel := open(t.Context(), t, conn, "a.test:1")
			other := <-machine.upstream

			go func() { _ = other.out.Close() }()
			go func() { _ = tunnel.up.Close() }()

			_, _ = io.Copy(io.Discard, tunnel.down)
			_ = tunnel.down.Close()

			if !closed(other) {
				t.Fatalf("tunnel %d left its other side open", i)
			}
		}

		if conn.Err() != nil {
			t.Error(conn.Err())
		}
	})
}

// A guest that opens and drops tunnels without a pause ends its own session,
// and leaves nothing open.
func TestTunnelChurn(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		machine := start(t)
		conn := machine.session(t, "1")
		opened := 0

		for conn.Err() == nil && opened < 1000 {
			ctx, cancel := context.WithCancel(t.Context())
			open(ctx, t, conn, "a.test:1")
			cancel()
			synctest.Wait()

			opened++
		}

		if err := <-machine.ended; !errors.Is(err, guestconn.ErrLimit) {
			t.Errorf("after %d tunnels: %v", opened, err)
		}

		for range len(machine.upstream) {
			if !closed(<-machine.upstream) {
				t.Error("a tunnel's other side is open")
			}
		}
	})
}

func TestEndReasons(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		machine := start(t)
		expect := func(want error) {
			t.Helper()

			if got := <-machine.ended; !errors.Is(got, want) {
				t.Errorf("ended with %v, want %v", got, want)
			}
		}

		_ = machine.dial().Close()
		expect(io.EOF) // during the handshake

		_ = machine.connect(t)
		expect(guestconn.ErrNoHello)

		send(t, machine.session(t, "1"), http.MethodPost, "http://host/nothing", http.NoBody)
		expect(guestconn.ErrStream)

		_ = machine.session(t, "2").Close()
		expect(guestconn.ErrLost)

		_ = machine.session(t, "3")
		last := machine.session(t, "4")
		expect(guestconn.ErrSuperseded)

		tunnel := open(t.Context(), t, last, "a.test:1")
		other := <-machine.upstream

		// The listener closes while a session and its tunnel live.
		_ = machine.listener.Close()

		err := machine.stop()
		if err != nil || !closed(other) {
			t.Errorf("Serve returned %v, and left the tunnel's other side open", err)
		}

		expect(guestconn.ErrStopped)

		_, err = io.Copy(io.Discard, tunnel.down)
		if err == nil {
			t.Error("the tunnel ended without an error")
		}
	})
}
