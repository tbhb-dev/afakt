// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmproxy

import (
	"cmp"
	"net"
	"time"
)

// Tunnel is one end of a connection in memory, between a tunnel of the guest
// connection and the proxy. Unlike an end of [net.Pipe], it can close what it
// sends and go on receiving.
type Tunnel struct {
	net.Conn // what this end receives

	send net.Conn
}

// tunnel makes the two ends of a connection.
func tunnel() (*Tunnel, *Tunnel) {
	upGuest, upProxy := net.Pipe()
	downGuest, downProxy := net.Pipe()

	return &Tunnel{Conn: downGuest, send: upGuest}, &Tunnel{Conn: upProxy, send: downProxy}
}

// Write sends to the other end.
//
//nolint:wrapcheck // A connection passes its errors through.
func (t *Tunnel) Write(data []byte) (int, error) { return t.send.Write(data) }

// WriteTimeout is how long one write of the guest connection's tunnel may take.
// It's as long as the proxy waits for an agent to read.
func (*Tunnel) WriteTimeout() time.Duration { return stallTimeout }

// CloseWrite ends what the other end receives.
func (t *Tunnel) CloseWrite() error { return t.send.Close() } //nolint:wrapcheck // as above

// Close closes both directions.
func (t *Tunnel) Close() error {
	return cmp.Or(t.send.Close(), t.Conn.Close()) //nolint:wrapcheck // as above
}

// SetDeadline sets both deadlines.
//
//nolint:wrapcheck // as above
func (t *Tunnel) SetDeadline(at time.Time) error {
	return cmp.Or(t.SetReadDeadline(at), t.SetWriteDeadline(at))
}

// SetWriteDeadline limits how long a send may wait for the other end.
//
//nolint:wrapcheck // as above
func (t *Tunnel) SetWriteDeadline(at time.Time) error { return t.send.SetWriteDeadline(at) }
