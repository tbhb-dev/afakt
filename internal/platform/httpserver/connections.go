// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// handshakeLimit is how long a TLS handshake gets, and unprovenLimit how long a
	// connection gets until a request on it has passed Caller. RFC 0023, "Limits".
	handshakeLimit = 5 * time.Second
	unprovenLimit  = 10 * time.Second
)

// The states of a visit. It leaves unproven once, for one of the others.
const (
	unproven uint32 = iota
	proven          // A request on it has passed Caller.
	expired         // It has lasted past unprovenLimit without that.
)

// visit is what a server with TLS or MaxUnproven keeps of one connection.
type visit struct {
	raw   net.Conn      // Under TLS, so that closing it never waits for the other side.
	state atomic.Uint32 //exhaustruct:optional
	free  func()        // Gives its place back, and only once.
	timer *time.Timer   //exhaustruct:optional // Nil without MaxUnproven.
}

type visitKey struct{} // Holds the visit of a connection.

// prove keeps the connection past unprovenLimit, and gives its place back.
func (v *visit) prove() {
	if v.state.CompareAndSwap(unproven, proven) {
		v.leave()
	}
}

// leave ends the wait for a proof, after one or at the close of the connection.
func (v *visit) leave() {
	if v.timer != nil {
		v.timer.Stop()
	}

	v.free()
}

func (v *visit) expire() {
	if v.state.CompareAndSwap(unproven, expired) {
		_ = v.raw.Close()

		v.free()
	}
}

// visitOf returns the visit of the connection of a request with the context ctx, or nil.
func visitOf(ctx context.Context) *visit {
	kept, _ := ctx.Value(visitKey{}).(*visit)

	return kept
}

// clearConn is a connection without TLS.
type clearConn struct {
	net.Conn
	*visit
}

func (c *clearConn) Close() error {
	defer c.leave()

	return c.Conn.Close()
}

// CloseWrite lets net/http end its half first, so that an answer to a request whose body it
// didn't read arrives.
func (c *clearConn) CloseWrite() error {
	half, ok := c.Conn.(interface{ CloseWrite() error })
	if !ok {
		return nil
	}

	return half.CloseWrite()
}

// secureConn is a connection with TLS. net/http takes it for one by its methods.
type secureConn struct {
	*tls.Conn
	*visit
}

func (c *secureConn) Close() error {
	defer c.leave()

	err := c.Conn.Close()
	if err != nil {
		return fmt.Errorf("close: %w", err)
	}

	return nil
}

// HandshakeContext is what net/http calls on the connection's own goroutine, so that one
// handshake holds up no other. However long the server's timeouts are, it gets no more than
// handshakeLimit. A shorter one still ends it sooner, as net/http has it.
func (c *secureConn) HandshakeContext(ctx context.Context) error {
	limited, cancel := context.WithTimeout(ctx, handshakeLimit)
	defer cancel()

	err := c.Conn.HandshakeContext(limited)
	if err != nil {
		return fmt.Errorf("shake hands: %w", err)
	}

	return nil
}

// door gives each connection of a listener its visit, and lets the next one wait while all
// places are taken.
type door struct {
	net.Listener

	tls    *tls.Config   // Nil without TLS.
	places chan struct{} // One entry for each unproven connection. Nil without a limit.
	closed chan struct{}
	shut   func() // Closes closed, once.
}

// guard returns listener, or for a server with TLS or a limit of unproven connections, one
// that keeps a visit of each connection. The listeners of a server share places.
func (s *Server) guard(listener net.Listener) net.Listener {
	if s.tls == nil && s.places == nil {
		return listener
	}

	closed := make(chan struct{})

	return &door{
		Listener: listener, tls: s.tls, places: s.places, closed: closed,
		shut: sync.OnceFunc(func() { close(closed) }),
	}
}

// Accept waits for a place after it has a connection, and not before. Otherwise, an idle
// listener would hold one of the places that the others need.
func (d *door) Accept() (net.Conn, error) {
	raw, err := d.Listener.Accept()
	if err != nil {
		return nil, err
	}

	kept := &visit{raw: raw, free: func() {}}

	if d.places != nil {
		select {
		case d.places <- struct{}{}:
		case <-d.closed:
			_ = raw.Close()

			return nil, net.ErrClosed
		}

		kept.free = sync.OnceFunc(func() { <-d.places })
		kept.timer = time.AfterFunc(unprovenLimit, kept.expire)
	}

	if d.tls != nil {
		return &secureConn{Conn: tls.Server(raw, d.tls), visit: kept}, nil
	}

	return &clearConn{Conn: raw, visit: kept}, nil
}

// Close also ends an Accept that waits for a place.
func (d *door) Close() error {
	d.shut()

	return d.Listener.Close()
}

// connContext marks the context of a connection's requests with its visit, and with the
// server's own user if that's at the other end of a Unix socket.
func connContext(ctx context.Context, conn net.Conn) context.Context {
	switch guarded := conn.(type) {
	case *secureConn: // A server with TLS has no socket.
		return context.WithValue(ctx, visitKey{}, guarded.visit)
	case *clearConn:
		return withSocketUser(context.WithValue(ctx, visitKey{}, guarded.visit), guarded.Conn)
	default:
		return withSocketUser(ctx, conn)
	}
}

// closeUnproven gets a request ready for its refusal. A connection that has proven itself
// stays open. Any other ends.
func closeUnproven(writer http.ResponseWriter, request *http.Request) {
	if kept := visitOf(request.Context()); kept != nil && kept.state.Load() == proven {
		return
	}

	// Without this, net/http reads the body before it sends the answer.
	writer.Header().Set("Connection", "close")
}
