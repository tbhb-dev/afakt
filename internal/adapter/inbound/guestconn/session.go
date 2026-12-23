// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	// helloTimeout runs from the proof to the end of hello's body.
	helloTimeout = 2 * time.Second
	// writeTimeout is how long one write may wait for a guest to read.
	writeTimeout = 10 * time.Second
	pingInterval = 5 * time.Second
	// The page's limits on open streams and on what one of them can send ahead.
	maxStreams   = 144
	streamWindow = 64 << 10
)

// session is one authenticated connection, and the handler of its streams.
type session struct {
	*Guard // the connection, behind the limits on its frames

	server *server
	raw    net.Conn // the connection under TLS
	closed chan struct{}
	close  sync.Once

	greeted atomic.Bool // a hello arrived
	adopted atomic.Bool // and was accepted
	why     atomic.Pointer[error]
	lost    atomic.Pointer[error] // of the first read that failed

	mu      sync.Mutex
	over    bool // no more streams start
	streams sync.WaitGroup
	settle  func()      // frees the slot of an unready connection
}

// serve authenticates one connection and serves it until it closes.
func (s *server) serve(ctx context.Context, conn net.Conn) {
	secured, err := s.host.Accept(ctx, conn)
	if err != nil {
		<-s.unready
		s.config.Ended(err)

		return
	}

	current := &session{ //nolint:exhaustruct_v5 // the rest starts at zero
		Guard: NewGuard(secured), server: s, raw: secured.NetConn(), closed: make(chan struct{}),
	}
	deadline := time.AfterFunc(helloTimeout, func() { current.end(ErrNoHello) })
	current.settle = sync.OnceFunc(func() {
		deadline.Stop()
		<-s.unready
	})

	defer current.settle()

	stop := context.AfterFunc(ctx, func() { current.end(ErrStopped) })
	defer stop()

	// Guard isn't a TLS connection to net/http, so this is HTTP/2 as it is
	// inside TLS. Nothing that hasn't authenticated gets here.
	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	//nolint:exhaustruct_v5 // the fields that matter
	server := &http.Server{
		Handler:   current,
		Protocols: &protocols,
		// The guest decides what net/http would log.
		ErrorLog:          slog.NewLogLogger(slog.DiscardHandler, slog.LevelError),
		ReadHeaderTimeout: helloTimeout,
		HTTP2: &http.HTTP2Config{ //nolint:exhaustruct_v5 // the rest are Go's defaults
			MaxConcurrentStreams:          maxStreams,
			MaxReadFrameSize:              maxFrameBytes,
			MaxReceiveBufferPerStream:     streamWindow,
			MaxReceiveBufferPerConnection: maxUnacknowledgedBytes, // all streams' windows
			SendPingTimeout:               pingInterval,
			PingTimeout:                   pingInterval,
			WriteByteTimeout:              writeTimeout,
		},
	}
	// Serve ends once the connection is closed.
	_ = server.Serve(&single{session: current}) //nolint:exhaustruct_v5 // not yet accepted

	current.mu.Lock()
	current.over = true
	current.mu.Unlock()
	current.streams.Wait()
	s.config.Ended(current.reason())
}

// reason is why the connection closed. A limit comes first, then what the host
// ended it for.
func (s *session) reason() error {
	if err := s.Err(); err != nil {
		return err
	}

	if why := s.why.Load(); why != nil {
		return *why
	}

	if lost := s.lost.Load(); lost != nil {
		return fmt.Errorf("%w: %w", ErrLost, *lost)
	}

	return ErrLost
}

// Read keeps the first error, to say how a connection got lost.
func (s *session) Read(buf []byte) (int, error) {
	n, err := s.Guard.Read(buf)
	// net/http's own deadlines aren't the guest's doing.
	if err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
		s.lost.CompareAndSwap(nil, &err)
	}

	return n, err //nolint:wrapcheck // a Conn passes its errors through unchanged
}

// Close closes the connection under TLS, so that it never waits for the guest.
func (s *session) Close() error {
	s.close.Do(func() { close(s.closed) })

	return s.raw.Close() //nolint:wrapcheck // a Conn passes its errors through unchanged
}

// ServeHTTP serves one stream: hello, and after it a CONNECT. Any other one
// ends the session.
func (s *session) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	s.mu.Lock()
	over := s.over
	if !over {
		s.streams.Add(1)
	}
	s.mu.Unlock()

	if over {
		panic(http.ErrAbortHandler)
	}

	defer s.streams.Done()

	switch {
	case request.Method == http.MethodConnect && s.adopted.Load():
		s.connect(writer, request)
	case request.Method == http.MethodPost && request.URL.Path == "/v1/hello":
		s.hello(writer, request)
	default:
		s.end(ErrStream)
		panic(http.ErrAbortHandler)
	}
}

// end closes the connection. The first reason stays.
func (s *session) end(why error) {
	s.why.CompareAndSwap(nil, &why)
	_ = s.Close()
}

// hello accepts the first hello of a connection. After a bad one, the
// connection runs into its deadline.
func (s *session) hello(writer http.ResponseWriter, request *http.Request) {
	// net/http's own writer, on the handler's goroutine, so this can't fail.
	_ = http.NewResponseController(writer).SetWriteDeadline(time.Now().Add(writeTimeout))

	if !s.greeted.CompareAndSwap(false, true) {
		writer.WriteHeader(http.StatusConflict)

		return
	}

	var params guestv1.HelloParams

	body, err := io.ReadAll(io.LimitReader(request.Body, shared.MaxMessage+1))
	if err == nil {
		params, err = wirecheck.Decode[guestv1.HelloParams](s.server.checker, "HelloParams", body)
	}

	if err != nil {
		writer.WriteHeader(http.StatusBadRequest)

		return
	}

	if !s.server.adopt(s, params.SessionSeq) {
		s.end(ErrSuperseded)
		panic(http.ErrAbortHandler)
	}

	s.adopted.Store(true)
	s.settle()

	writer.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(writer, "{}") // the guest may be gone already
}

// single is a listener with one connection.
type single struct {
	session  *session
	accepted bool
}

func (l *single) Accept() (net.Conn, error) {
	if !l.accepted {
		l.accepted = true

		return l.session, nil
	}

	<-l.session.closed

	return nil, net.ErrClosed
}

func (*single) Close() error { return nil }

func (l *single) Addr() net.Addr { return l.session.LocalAddr() }
