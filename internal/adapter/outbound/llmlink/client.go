// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package llmlink sends a supervisor's model requests to the server over HTTP/2.
// The workload dials a private Unix socket.
package llmlink

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	pingAfter   = 15 * time.Second
	linkTimeout = 30 * time.Second
)

// Dial opens a connection to the server.
type Dial func(ctx context.Context) (net.Conn, error)

// Client is a [port.ModelLink] for one workload and its LLM profile.
type Client struct {
	//nolint:forbidigo // A socket on this computer, with long streams. New says what limits them.
	transport  *http.Transport
	workloadID string
	profile    string
	hung       func(context.Context)
}

// New returns a client that names the workload and profile in each request.
// Requests share a connection. Hung is called once per request that sees it time out.
// A model can stream an answer as long as the connection responds.
//
//nolint:forbidigo // Pings check the server connection. The write limit also covers the preface.
func New(dial Dial, workloadID, profile string, hung func(context.Context)) *Client {
	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	//nolint:exhaustruct_v5 // Go's defaults, and no proxy from the environment.
	return &Client{workloadID: workloadID, profile: profile, hung: hung, transport: &http.Transport{
		Protocols:          &protocols,
		DisableCompression: true,
		HTTP2: &http.HTTP2Config{
			SendPingTimeout:  pingAfter,
			PingTimeout:      linkTimeout,
			WriteByteTimeout: linkTimeout,
		},
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			conn, err := dial(ctx)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", port.ErrModelServerUnreachable, err)
			}

			return &socket{Conn: conn}, nil
		},
	}}
}

// Send posts message to the server.
func (c *Client) Send(
	ctx context.Context, host string, message io.Reader,
) (port.ModelResponse, error) {
	var none port.ModelResponse

	// The socket decides where this goes, so the URL's host means nothing.
	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"http://afakt/v1/llm/requests", message)
	if err != nil {
		return none, fmt.Errorf("make the request to the server: %w", err)
	}

	request.Header.Set("Content-Type", "message/http")
	request.Header.Set("X-Forwarded-Host", host)
	request.Header.Set("Afakt-Workload-Id", c.workloadID)
	request.Header.Set("Afakt-Profile", c.profile)

	// Remember the socket chosen by Go. A lost socket can cause different
	// stream errors, and Go may try to acquire a new socket for an unsent request.
	var used atomic.Pointer[socket]

	attempt, cancel := context.WithCancel(ctx)
	//nolint:exhaustruct_v5 // Only connection assignment and retries matter here.
	trace := &httptrace.ClientTrace{
		GetConn: func(string) {
			if used.Load().stalled() {
				cancel()
			}
		},
		GotConn: func(info httptrace.GotConnInfo) {
			if conn, ok := info.Conn.(*socket); ok && attempt.Err() == nil {
				used.Store(conn)
			}
		},
	}

	request = request.WithContext(httptrace.WithClientTrace(attempt, trace))
	//nolint:bodyclose // The caller closes it.
	response, err := c.transport.RoundTrip(request)
	if err != nil {
		cancel()

		return none, fmt.Errorf("send to the server: %w", c.sendError(ctx, used.Load(), err))
	}

	return port.ModelResponse{
		Status: response.StatusCode, Header: response.Header,
		Body: &answerBody{
			ReadCloser: response.Body, ctx: ctx, conn: used.Load(),
			cancel: cancel, hung: c.hung,
		},
	}, nil
}

func (c *Client) sendError(ctx context.Context, conn *socket, err error) error {
	ended := ctx.Err()
	if ended != nil {
		return fmt.Errorf("request ended: %w", ended)
	}

	if conn.stalled() || errors.Is(err, port.ErrModelServerHung) {
		c.hung(ctx)

		return fmt.Errorf("%w: %w", port.ErrModelServerHung, err)
	}

	return err
}

// socket records an I/O timeout before HTTP/2 closes the connection and wakes
// its streams. A ping error alone could also mean the peer closed the socket.
type socket struct {
	net.Conn

	timedOut atomic.Bool //exhaustruct:optional
}

// Read gives the peer time to answer an idle ping while detecting silence even
// if the ping can't be written. The socket times out before Go's ping timer.
//
//nolint:wrapcheck // Pass through the socket's errors.
func (s *socket) Read(p []byte) (int, error) {
	err := s.SetReadDeadline(time.Now().Add(linkTimeout))
	if err != nil {
		return 0, err
	}

	return s.result(s.Conn.Read(p))
}

func (s *socket) Write(p []byte) (int, error) {
	return s.result(s.Conn.Write(p))
}

func (s *socket) stalled() bool { return s != nil && s.timedOut.Load() }

//nolint:wrapcheck // Pass through errors other than a stalled socket.
func (s *socket) result(moved int, err error) (int, error) {
	if moved == 0 && errors.Is(err, os.ErrDeadlineExceeded) {
		s.timedOut.Store(true)

		// A write of the preface can fail before GotConn is called.
		return 0, fmt.Errorf("%w: %w", port.ErrModelServerHung, err)
	}

	return moved, err
}

type answerBody struct {
	io.ReadCloser

	ctx    context.Context //nolint:containedctx // The reader reports on the request that owns it.
	conn   *socket
	cancel context.CancelFunc
	hung   func(context.Context)
	once   sync.Once //exhaustruct:optional
}

//nolint:wrapcheck // Preserve the underlying body's read errors.
func (b *answerBody) Read(p []byte) (int, error) {
	read, err := b.ReadCloser.Read(p)
	if err == nil || errors.Is(err, io.EOF) || !b.conn.stalled() {
		return read, err
	}

	ended := b.ctx.Err()
	if ended != nil {
		return read, ended
	}

	b.once.Do(func() { b.hung(b.ctx) })

	return read, fmt.Errorf("%w: %w", port.ErrModelServerHung, err)
}

//nolint:wrapcheck // Preserve the underlying body's close error.
func (b *answerBody) Close() error {
	defer b.cancel()

	return b.ReadCloser.Close()
}
