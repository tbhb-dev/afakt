// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

// stranger is a connection of somebody who proves nothing.
type stranger struct {
	gone chan time.Duration // How long the server kept the connection.
}

// silent opens a connection, and says nothing.
func (m inMemory) silent(t *testing.T) stranger {
	t.Helper()

	return watch(m.mustDial(t))
}

func watch(conn net.Conn) stranger {
	watched := stranger{gone: make(chan time.Duration, 1)}
	began := time.Now()

	go func() {
		_, _ = io.Copy(io.Discard, conn)

		watched.gone <- time.Since(began)

		_ = conn.Close()
	}()

	return watched
}

// repeat writes data each second until the connection ends.
func repeat(conn net.Conn, data []byte) {
	go func() {
		for {
			time.Sleep(time.Second)

			_, err := conn.Write(data)
			if err != nil {
				return
			}
		}
	}()
}

// drips opens a connection, and sends a handshake byte by byte.
func (m inMemory) drips(t *testing.T) stranger {
	t.Helper()

	conn := m.mustDial(t)
	watched := watch(conn)

	_, err := conn.Write([]byte{22, 3, 1, 2, 0}) // The head of a record of 512 bytes.
	requireOK(t, err)
	repeat(conn, []byte{1})

	return watched
}

// handshaken opens a connection, does the handshake, and returns both its ends of TLS.
func (m inMemory) handshaken(t *testing.T, config *tls.Config) (*tls.Conn, stranger) {
	t.Helper()

	config = config.Clone()
	config.NextProtos = []string{"h2"}
	secure := tls.Client(m.mustDial(t), config)
	requireOK(t, secure.HandshakeContext(t.Context()))

	return secure, watch(secure)
}

// pings opens a connection, and speaks HTTP/2 without a request.
func (m inMemory) pings(t *testing.T, config *tls.Config) stranger {
	t.Helper()

	conn, watched := m.handshaken(t, config)

	_, err := conn.Write([]byte(preface + emptySettings))
	requireOK(t, err)
	repeat(conn, []byte(ping))

	return watched
}

// opening is how a stranger opens a connection, and how long it then keeps its place.
type opening struct {
	open func(*testing.T, inMemory, parties) stranger
	wait time.Duration
}

func openings() map[string]opening {
	return map[string]opening{
		"silent": {func(t *testing.T, m inMemory, _ parties) stranger {
			t.Helper()

			return m.silent(t)
		}, handshakeLimit},
		"a slow handshake": {func(t *testing.T, m inMemory, _ parties) stranger {
			t.Helper()

			return m.drips(t)
		}, handshakeLimit},
		"pings": {func(t *testing.T, m inMemory, with parties) stranger {
			t.Helper()

			return m.pings(t, with.clientConfig())
		}, unprovenLimit},
	}
}

// Safety: strangers that hold every place lose it in time, so that a good caller gets in.
func TestStrangersDontLockOut(t *testing.T) {
	t.Parallel()

	for name, test := range openings() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) { lockOut(t, test) })
		})
	}
}

// lockOut fills all places with strangers, and then lets a good caller try.
func lockOut(t *testing.T, test opening) {
	t.Helper()

	const places = 64

	with := newParties(t)
	opts := patient(with.options())
	opts.MaxUnproven = places
	server := startPipes(t, secureMux(), opts)

	held := make([]stranger, 0, places)
	for range places {
		held = append(held, test.open(t, server, with))
	}

	worker := newClient(t, with.clientConfig(with.worker), server.dial)
	began := time.Now()
	got := worker.request(t.Context(), checkedRoute, "")

	if waited := time.Since(began); got.status != http.StatusOK || waited != test.wait {
		t.Errorf("a good caller: %d %v after %s, want %s", got.status, got.err, waited, test.wait)
	}

	for _, one := range held {
		if kept := <-one.gone; kept != test.wait {
			t.Errorf("a stranger's connection lasted %s, want %s", kept, test.wait)
		}
	}

	worker.CloseIdleConnections()
	server.end(t)
}

// Proven connections hold no place.
func TestProvenHoldNoPlace(t *testing.T) {
	t.Parallel()

	const places = 64

	synctest.Test(t, func(t *testing.T) {
		with := newParties(t)
		opts := patient(with.options())
		opts.MaxUnproven = places
		server := startPipes(t, secureMux(), opts)
		began := time.Now()

		workers := make([]*client, places+1)
		for i := range workers {
			workers[i] = newClient(t, with.clientConfig(with.worker), server.dial)

			got := workers[i].request(t.Context(), checkedRoute, "")
			if got.status != http.StatusOK {
				t.Fatalf("worker %d: %d %v", i, got.status, got.err)
			}
		}

		if waited := time.Since(began); waited != 0 {
			t.Errorf("proven connections made others wait %s", waited)
		}

		time.Sleep(3 * unprovenLimit)

		for i, worker := range workers {
			got := worker.request(t.Context(), checkedRoute, "")
			if got.status != http.StatusOK || worker.dials.Load() != 1 {
				t.Errorf("worker %d after the limit: %d %v, %d connections",
					i, got.status, got.err, worker.dials.Load())
			}

			worker.CloseIdleConnections()
		}

		server.end(t)
	})
}

// A stranger's request that runs on an open route doesn't keep its connection.
func TestOpenRouteEndsAtLimit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		with := newParties(t)
		opts := patient(with.options())
		opts.MaxUnproven, opts.Open = 1, []string{heldRoute}
		server := startPipes(t, secureMux(), opts)
		nobody := newClient(t, with.clientConfig(), server.dial)
		began := time.Now()

		got := nobody.request(t.Context(), heldRoute, "")

		if waited := time.Since(began); got.err == nil || waited != unprovenLimit {
			t.Errorf("the open route: %d %v after %s", got.status, got.err, waited)
		}

		server.end(t)
	})
}

// Without a limit, any number of connections that prove nothing are served at once, and
// each lasts as long as the server's own timeouts let it, apart from its handshake.
func TestNoLimit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		with := newParties(t)
		server := startPipes(t, secureMux(), patient(with.options()))
		began := time.Now()

		silent := make([]stranger, 0, 65)
		for range cap(silent) {
			silent = append(silent, server.silent(t))
		}

		talking := server.pings(t, with.clientConfig())

		if waited := time.Since(began); waited != 0 {
			t.Errorf("a connection waited %s", waited)
		}

		for _, one := range silent {
			if kept := <-one.gone; kept != handshakeLimit {
				t.Errorf("a silent connection lasted %s", kept)
			}
		}

		time.Sleep(3 * unprovenLimit)

		select {
		case kept := <-talking.gone:
			t.Errorf("a connection ended after %s", kept)
		default:
		}

		server.end(t)
	})
}

// halfRequest is the head of a HEADERS frame of 64 bytes, and one of them.
const halfRequest = "\x00\x00\x40\x01\x05\x00\x00\x00\x01\x82"

// Safety: a place comes back however its connection ends, and only once.
func TestPlacesComeBack(t *testing.T) {
	t.Parallel()

	const places, rounds = 8, 250

	synctest.Test(t, func(t *testing.T) {
		with := newParties(t)
		opts := patient(with.options())
		opts.MaxUnproven = places
		server := startPipes(t, secureMux(), opts)
		began := time.Now()

		var all sync.WaitGroup

		for range rounds {
			all.Go(func() { breaksInHandshake(t, server) })
			all.Go(func() { breaksInRequest(t, server, with.clientConfig()) })
			all.Go(func() { isRefused(t, server, with.clientConfig()) })
			all.Go(func() { isRefused(t, server, with.clientConfig(with.worker)) })
		}

		all.Wait()
		synctest.Wait()

		if waited := time.Since(began); waited != 0 {
			t.Errorf("places came back only after %s", waited)
		}

		if taken := len(server.server.places); taken != 0 {
			t.Errorf("%d places are still taken", taken)
		}

		// One of each, past the limit, which frees it before its connection closes.
		server.pings(t, with.clientConfig())
		time.Sleep(2 * unprovenLimit)
		synctest.Wait()

		if taken := len(server.server.places); taken != 0 {
			t.Errorf("after the limit, %d places are still taken", taken)
		}

		server.end(t)
	})
}

func breaksInHandshake(t *testing.T, server inMemory) {
	t.Helper()

	conn, err := server.dial(t.Context())
	if err != nil {
		t.Error(err)

		return
	}

	// It returns once the server reads, so once the connection has its place.
	_, err = conn.Write([]byte{22, 3, 1, 2, 0})

	err = errors.Join(err, conn.Close())
	if err != nil {
		t.Error(err)
	}
}

func breaksInRequest(t *testing.T, server inMemory, config *tls.Config) {
	t.Helper()

	conn, err := server.dial(t.Context())
	if err != nil {
		t.Error(err)

		return
	}

	config.NextProtos = []string{"h2"}
	secure := tls.Client(conn, config)

	err = secure.HandshakeContext(t.Context())
	if err != nil {
		t.Error(err)

		return
	}

	go func() { _, _ = io.Copy(io.Discard, secure) }()

	_, err = secure.Write([]byte(preface + emptySettings + halfRequest))

	err = errors.Join(err, conn.Close())
	if err != nil {
		t.Error(err)
	}
}

// isRefused makes a request that a worker passes, and nobody else, and then breaks off.
func isRefused(t *testing.T, server inMemory, config *tls.Config) {
	t.Helper()

	worker := newClient(t, config, server.dial)

	got := worker.request(t.Context(), checkedRoute, "")

	want := http.StatusOK
	if len(config.Certificates) == 0 {
		want = http.StatusUnauthorized
	}

	if got.status != want {
		t.Errorf("got %d %v, want %d", got.status, got.err, want)
	}

	worker.CloseIdleConnections()
}

// deaf opens a connection that speaks HTTP/2 and reads nothing, so that the server can't
// tell it to leave.
func (m inMemory) deaf(t *testing.T, config *tls.Config) net.Conn {
	t.Helper()

	config.NextProtos = []string{"h2"}
	secure := tls.Client(m.mustDial(t), config)
	requireOK(t, secure.HandshakeContext(t.Context()))

	_, err := secure.Write([]byte(preface + emptySettings))
	requireOK(t, err)

	return secure.NetConn()
}

// stopCase is what holds a connection when the server stops.
type stopCase struct {
	places, silent int
	held           bool // A deaf connection holds a place first.
}

// Liveness: neither a connection in its handshake nor one that waits for a place holds up
// the stop.
func TestStopDuringHandshake(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]stopCase{
		"in the handshake":             {places: 0, silent: 3, held: false},
		"in the handshake, with limit": {places: 8, silent: 3, held: false},
		"waits for a place":            {places: 1, silent: 1, held: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) { stopBeside(t, test) })
		})
	}
}

func stopBeside(t *testing.T, test stopCase) {
	t.Helper()

	const stopLimit = 2 * time.Second

	with := newParties(t)
	opts := patient(with.options())
	opts.MaxUnproven, opts.StopLimit = test.places, stopLimit
	server := startPipes(t, secureMux(), opts)

	if test.held {
		conn := server.deaf(t, with.clientConfig())
		defer func() { _ = conn.Close() }()
	}

	held := make([]stranger, 0, test.silent)
	for range test.silent {
		held = append(held, server.silent(t))
	}

	synctest.Wait()

	began := time.Now()

	server.end(t)

	// end sleeps a minute after Run returns.
	if waited := time.Since(began) - time.Minute; waited > stopLimit {
		t.Errorf("the server ended %s after the stop", waited)
	}

	for _, one := range held {
		if kept := <-one.gone; kept >= time.Second {
			t.Errorf("a connection stayed %s", kept)
		}
	}
}

// A server with a limit and without TLS keeps the same limit, and knows its own user on the
// socket.
func TestLimitWithoutTLS(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var opts Options

		opts.MaxUnproven = 1
		opts.Caller = func(request *http.Request) (Caller, error) {
			if request.Header.Get("Known") == "" {
				return Caller{}, problemdetails.New(http.StatusForbidden, "NotAllowed", "no")
			}

			return Caller{Actor: "one"}, nil
		}
		server := startPipes(t, secureMux(), patient(opts))
		silent := server.silent(t)

		if kept := <-silent.gone; kept != unprovenLimit {
			t.Errorf("a silent connection lasted %s", kept)
		}

		conn := server.mustDial(t)

		first := send(conn, checkedRoute, "", "Known: yes")
		second := send(conn, checkedRoute, "")
		third := send(conn, checkedRoute, "", "Known: yes")

		if first.status != http.StatusOK || second.status != http.StatusForbidden ||
			second.close || third.status != http.StatusOK {
			t.Errorf("one connection got %d, %d, close %t, and %d %v",
				first.status, second.status, second.close, third.status, third.err)
		}

		requireOK(t, conn.Close())
		server.end(t)
	})
}

func TestSocketUserWithLimit(t *testing.T) {
	t.Parallel()

	var opts Options

	opts.MaxUnproven = 1
	server := start(t, routes(new(atomic.Int32), openRoute, closedRoute), opts)

	for range 3 {
		got := ask(t, "unix", server.socket, closedRoute, body)
		if got.status != http.StatusOK || !strings.Contains(got.body, "known=true") {
			t.Errorf("own user: %d %q %v", got.status, got.body, got.err)
		}
	}
}
