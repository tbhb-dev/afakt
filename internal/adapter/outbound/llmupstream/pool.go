// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmupstream

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"os"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
)

const idleTimeout = 30 * time.Second

// countedConn counts wire bytes, including a partial TLS record on a failed
// write. A zero-byte TLS Write alone cannot establish that nothing was sent.
type countedConn struct {
	net.Conn

	written int64
}

func (c *countedConn) Write(data []byte) (int, error) {
	n, err := c.Conn.Write(data)
	c.written += int64(n)

	return n, err //nolint:wrapcheck // A connection's errors pass unchanged.
}

type connection struct {
	raw    *countedConn
	tls    *tls.Conn
	input  *source
	reader *bufio.Reader
}

// watch closes the connection on cancellation and fences that close before reuse.
func (c *connection) watch(ctx context.Context) func() {
	// A raw close fails every blocked call, even if TLS is writing.
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		_ = c.raw.Close()

		close(done)
	})

	return func() {
		if !stop() {
			<-done
		}
	}
}

type idleConn struct {
	conn  *connection
	ready chan bool
}

// keep holds one idle connection per scope. A read while idle detects a peer
// close or unsolicited data. No response bytes can be carried into a new request.
func (c *Client) keep(scope port.ModelScope, conn *connection) {
	expires := time.Now().Add(idleTimeout)

	err := conn.raw.SetDeadline(expires)
	if err != nil {
		_ = conn.raw.Close()

		return
	}

	idle := &idleConn{conn: conn, ready: make(chan bool, 1)}

	c.mu.Lock()
	previous := c.idle[scope]
	c.idle[scope] = idle
	c.mu.Unlock()

	if previous != nil {
		_ = previous.conn.raw.Close()
	}

	go func() {
		var probe [1]byte

		size, err := conn.tls.Read(probe[:])

		c.mu.Lock()
		current := c.idle[scope] == idle

		if current {
			delete(c.idle, scope)
		}

		c.mu.Unlock()

		usable := !current && size == 0 &&
			errors.Is(err, os.ErrDeadlineExceeded) && time.Now().Before(expires)
		if !usable {
			_ = conn.raw.Close()
		}

		idle.ready <- usable
	}()
}

func (c *Client) take(ctx context.Context, scope port.ModelScope) *connection {
	c.mu.Lock()
	idle := c.idle[scope]
	delete(c.idle, scope)
	c.mu.Unlock()

	if idle == nil {
		return nil
	}

	// Give a pending peer close precedence over the probe's deadline, then
	// wait for the idle read to end before starting the exchange.
	err := idle.conn.raw.SetDeadline(time.Now().Add(time.Millisecond))
	if err != nil {
		_ = idle.conn.raw.Close()
	}

	select {
	case usable := <-idle.ready:
		if usable {
			return idle.conn
		}
	case <-ctx.Done():
		_ = idle.conn.raw.Close()
	}

	return nil
}

// body returns the connection to the pool only after a clean EOF and Close.
// Closing early never drains an unfinished stream.
type body struct {
	io.Reader

	release func(bool)
	whole   bool
}

func (b *body) Read(data []byte) (int, error) {
	n, err := b.Reader.Read(data)
	b.whole = err == io.EOF

	return n, err //nolint:wrapcheck // A reader's errors pass unchanged.
}

func (b *body) Close() error {
	if b.release != nil {
		b.release(b.whole)
		b.release = nil
	}

	return nil
}
