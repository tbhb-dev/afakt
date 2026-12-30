// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"sync"
)

// served is an HTTP/2 server on the one connection from the supervisor, without TLS.
type served struct {
	server *http.Server
	gone   chan struct{} // closes once the connection has ended
	done   chan struct{} // closes once Serve has returned
}

// serveOne serves handler on conn.
func serveOne(conn net.Conn, handler http.Handler) *served {
	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	only := &oneConn{ //nolint:exhaustruct_v5 // The once starts unused.
		conn: make(chan net.Conn, 1), closed: make(chan struct{}),
	}
	only.conn <- conn

	limits := new(http.HTTP2Config)
	limits.MaxConcurrentStreams = maxCalls

	// No timeout: the supervisor is on the same computer, and calls whenever it has something to ask.
	server := new(http.Server)
	server.Handler, server.Protocols, server.HTTP2 = handler, &protocols, limits
	server.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	server.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateClosed {
			_ = only.Close()
		}
	}

	made := &served{server: server, gone: only.closed, done: make(chan struct{})}

	go func() {
		defer close(made.done)

		_ = server.Serve(only) // It ends with the connection, or with stop.
	}()

	return made
}

// stop lets the answers that are on their way arrive, and then ends the server.
func (s *served) stop(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, lastLimit)
	defer cancel()

	if s.server.Shutdown(ctx) != nil {
		_ = s.server.Close()
	}

	<-s.done
}

// oneConn is a listener with one connection.
type oneConn struct {
	conn   chan net.Conn
	closed chan struct{}
	once   sync.Once
}

// Accept returns the connection once, and then waits for Close.
func (l *oneConn) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conn:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

// Close ends the listener.
func (l *oneConn) Close() error {
	l.once.Do(func() { close(l.closed) })

	return nil
}

// Addr returns an address of no use.
func (*oneConn) Addr() net.Addr { return &net.UnixAddr{Name: "supervisor", Net: "unix"} }
