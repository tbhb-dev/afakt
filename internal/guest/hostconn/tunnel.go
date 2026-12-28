// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostconn

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// drainTimeout is how long a closed tunnel still reads what the host sends.
const drainTimeout = 10 * time.Second

// TunnelError reports a refusal by the host.
type TunnelError struct {
	StatusCode int
}

func (e *TunnelError) Error() string { return fmt.Sprintf("CONNECT refused: %d", e.StatusCode) }

// Tunnel carries one connection through the host. The host decides whether
// the requested destination is allowed.
type Tunnel struct {
	net.Conn // reads, and their deadlines

	send    net.Conn
	cancel  context.CancelFunc
	remote  net.Addr
	local   net.Addr
	done    chan struct{}
	readErr error
	closing sync.Once
}

// Dial opens a CONNECT stream on the existing session. The context bounds
// opening the stream. A destination half-close ends the whole tunnel.
func (s *Session) Dial(dialCtx context.Context, name string, port uint16) (*Tunnel, error) {
	authority := net.JoinHostPort(name, strconv.Itoa(int(port)))
	written := make(chan struct{})
	//nolint:exhaustruct_v5 // only the request end
	trace := &httptrace.ClientTrace{
		WroteRequest: func(httptrace.WroteRequestInfo) { close(written) },
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(dialCtx))
	stop := context.AfterFunc(dialCtx, cancel)
	body, send := net.Pipe()
	//nolint:exhaustruct_v5 // the target authority is independent of the session address
	request := (&http.Request{
		Method: http.MethodConnect, URL: &url.URL{Scheme: "http", Host: "host"},
		Host: authority, Body: body, ContentLength: -1, Header: make(http.Header),
	}).WithContext(httptrace.WithClientTrace(ctx, trace))

	response, err := s.client.RoundTrip(request)

	if !stop() || err != nil {
		_ = send.Close()
		if response != nil {
			_ = response.Body.Close()
		}

		cancel()

		return nil, fmt.Errorf("CONNECT: %w", cmp.Or(context.Cause(dialCtx), err))
	}

	if response.StatusCode != http.StatusOK {
		_ = send.Close()
		_ = response.Body.Close()

		cancel()

		return nil, &TunnelError{StatusCode: response.StatusCode}
	}

	recv, writer := net.Pipe()
	tunnel := &Tunnel{ //nolint:exhaustruct_v5 // readErr is set when the response ends
		Conn: recv, send: send, cancel: cancel, remote: tunnelAddr(authority),
		local: s.raw.LocalAddr(), done: make(chan struct{}),
	}

	go tunnel.receive(ctx, writer, response.Body, written)

	return tunnel, nil
}

// Read receives bytes, preserving a stream failure as a read error.
func (t *Tunnel) Read(data []byte) (int, error) {
	read, err := t.Conn.Read(data)
	if errors.Is(err, io.EOF) {
		<-t.done

		err = cmp.Or(t.readErr, err)
	}

	return read, closedError(err)
}

// Write sends bytes to the host.
func (t *Tunnel) Write(data []byte) (int, error) {
	n, err := t.send.Write(data)

	return n, closedError(err)
}

// CloseWrite ends the request while allowing the response to be read.
func (t *Tunnel) CloseWrite() error { return t.send.Close() }

// Close ends the upload and unblocks pending operations. The receiver drains
// the response in the background, for at most drainTimeout.
func (t *Tunnel) Close() error {
	t.closing.Do(func() {
		_ = t.send.Close()
		_ = t.Conn.Close()

		go func() {
			select {
			case <-t.done:
			case <-time.After(drainTimeout):
				t.cancel()
			}
		}()
	})

	return nil
}

// SetWriteDeadline applies to future and pending writes.
func (t *Tunnel) SetWriteDeadline(at time.Time) error {
	return closedError(t.send.SetWriteDeadline(at))
}

// SetReadDeadline applies to future and pending reads.
func (t *Tunnel) SetReadDeadline(at time.Time) error {
	return closedError(t.Conn.SetReadDeadline(at))
}

// SetDeadline applies to both directions.
//
//nolint:wrapcheck // A connection passes its errors through.
func (t *Tunnel) SetDeadline(at time.Time) error {
	return cmp.Or(t.SetReadDeadline(at), t.SetWriteDeadline(at))
}

// LocalAddr returns the guest's address on the session.
func (t *Tunnel) LocalAddr() net.Addr { return t.local }

// RemoteAddr returns the destination requested of the host.
func (t *Tunnel) RemoteAddr() net.Addr { return t.remote }

// receive preserves the HTTP/2 response's end reason through the local pipe.
// When the response ends, close the upload before closing the response body.
func (t *Tunnel) receive(
	ctx context.Context, writer net.Conn, body io.ReadCloser, written <-chan struct{},
) {
	_, t.readErr = io.Copy(writer, body)
	if errors.Is(t.readErr, io.ErrClosedPipe) {
		// Close stopped the local reader, but the peer may still be reading.
		_, t.readErr = io.Copy(io.Discard, body)
	}

	if t.readErr != nil {
		t.cancel()
	}

	_ = t.send.Close()
	// Closing the response body before the request ends can reset the stream.
	select {
	case <-written:
	case <-ctx.Done():
	}

	_ = body.Close()

	t.cancel()
	close(t.done)

	_ = writer.Close()
}

func closedError(err error) error {
	if errors.Is(err, io.ErrClosedPipe) {
		return net.ErrClosed
	}

	return err
}

type tunnelAddr string

func (a tunnelAddr) Network() string { return "tcp" }
func (a tunnelAddr) String() string  { return string(a) }
