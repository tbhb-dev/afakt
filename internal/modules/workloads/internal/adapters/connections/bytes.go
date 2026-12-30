// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package connections

import (
	"cmp"
	"context"
	"io"
	"net"
	"sync"
	"time"
)

// flushLimit is how long what the endpoint has written may take to reach the program once the endpoint has closed.
const flushLimit = 10 * time.Second

// join passes the bytes of a program and its site on both ways, until both directions have ended, one of them breaks,
// or ctx ends.
func join(ctx context.Context, program Stream, site Conn) {
	shut := sync.OnceFunc(func() {
		_ = program.Close()
		_ = site.Close()
	})
	defer shut()
	defer context.AfterFunc(ctx, shut)()

	var sending sync.WaitGroup

	sending.Go(func() { pass(site, program, shut) })
	pass(program, site, shut)
	sending.Wait()
}

// half is one side of a connection, which can end what it receives.
type half interface {
	io.Writer
	CloseWrite() error
}

// pass copies one direction, and passes its end on.
func pass(into half, from io.Reader, broken func()) {
	_, err := io.Copy(into, from)
	if err == nil {
		err = into.CloseWrite()
	}

	if err != nil {
		broken()
	}
}

// pipes is a net.Conn over a stream, for TLS and HTTP, which set deadlines.
type pipes struct {
	net.Conn // what the program sends

	out net.Conn // what the program receives
}

// Write sends to the program.
func (p *pipes) Write(data []byte) (int, error) { return p.out.Write(data) }

// CloseWrite ends what the program receives.
func (p *pipes) CloseWrite() error { return p.out.Close() }

// Close closes both directions.
//
//nolint:wrapcheck // A connection passes its errors through.
func (p *pipes) Close() error { return cmp.Or(p.out.Close(), p.Conn.Close()) }

// SetDeadline sets both deadlines.
func (p *pipes) SetDeadline(at time.Time) error {
	return cmp.Or(p.SetReadDeadline(at), p.SetWriteDeadline(at)) //nolint:wrapcheck // as above
}

// SetWriteDeadline limits how long a send may wait for the program.
func (p *pipes) SetWriteDeadline(at time.Time) error { return p.out.SetWriteDeadline(at) }

// over returns a connection over stream. The caller calls finish once it's done with the connection, which passes on
// what was written and then closes the stream.
func over(ctx context.Context, stream Stream) (net.Conn, func()) {
	reading, feed := net.Pipe()
	drain, writing := net.Pipe()
	stop := context.AfterFunc(ctx, func() { _ = stream.Close() })

	var receiving, sending sync.WaitGroup

	receiving.Go(func() {
		_, _ = io.Copy(feed, stream) // The endpoint sees the end either way.
		_ = feed.Close()
	})
	sending.Go(func() {
		_, err := io.Copy(stream, drain)
		if err == nil {
			_ = stream.CloseWrite()
		}

		_ = drain.Close()
	})

	conn := &pipes{Conn: reading, out: writing}

	return conn, func() {
		_ = conn.Close()
		slow := time.AfterFunc(flushLimit, func() { _ = stream.Close() })

		sending.Wait()
		slow.Stop()

		_ = stream.Close()

		stop()
		receiving.Wait()
	}
}
