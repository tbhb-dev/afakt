// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package llmlink sends a supervisor's model requests to the server over HTTP/2.
// The dialed connection encrypts, so the package adds no TLS of its own.
package llmlink

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	pingAfter    = 15 * time.Second
	pingTimeout  = 15 * time.Second
	writeTimeout = 30 * time.Second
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
// Requests share a connection. Hung is called once per request that detects silence.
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
			PingTimeout:      pingTimeout,
			WriteByteTimeout: writeTimeout,
		},
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			conn, err := dial(ctx)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", port.ErrModelServerUnreachable, err)
			}

			return conn, nil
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

	//nolint:bodyclose // The caller closes it.
	response, err := c.transport.RoundTrip(request)
	if err != nil {
		return none, fmt.Errorf("send to the server: %w", c.sendError(ctx, err))
	}

	return port.ModelResponse{
		Status: response.StatusCode, Header: response.Header,
		Body: &answerBody{ReadCloser: response.Body, ctx: ctx, hung: c.hung},
	}, nil
}

func (c *Client) sendError(ctx context.Context, err error) error {
	ended := ctx.Err()
	if ended != nil {
		return fmt.Errorf("request ended: %w", ended)
	}

	if !errors.Is(err, port.ErrModelServerUnreachable) &&
		(lostPing(err) || errors.Is(err, os.ErrDeadlineExceeded)) {
		c.hung(ctx)

		return fmt.Errorf("%w: %w", os.ErrDeadlineExceeded, err)
	}

	return err
}

// Go's HTTP/2 transport sets this private error when a ping goes unanswered.
func lostPing(err error) bool {
	return err != nil && err.Error() == "http2: client connection lost"
}

type answerBody struct {
	io.ReadCloser

	ctx     context.Context //nolint:containedctx // The reader reports on the request that owns it.
	hung    func(context.Context)
	once    sync.Once //exhaustruct:optional
	failure error     //exhaustruct:optional
}

//nolint:wrapcheck // Preserve the underlying body's read errors.
func (b *answerBody) Read(p []byte) (int, error) {
	read, err := b.ReadCloser.Read(p)
	if !lostPing(err) {
		return read, err
	}

	b.once.Do(func() {
		b.failure = b.ctx.Err()
		if b.failure == nil {
			b.hung(b.ctx)
			b.failure = fmt.Errorf("%w: %w", os.ErrDeadlineExceeded, err)
		}
	})

	return read, b.failure
}
