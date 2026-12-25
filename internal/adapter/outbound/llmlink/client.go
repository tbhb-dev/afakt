// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package llmlink sends a supervisor's model requests to the server over HTTP/2.
// The dialed connection encrypts, so the package adds no TLS of its own.
package llmlink

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"

	"go.tbhb.dev/afakt/internal/domain/port"
)

// Dial opens a connection to the server.
type Dial func(ctx context.Context) (net.Conn, error)

// Client is a [port.ModelLink] for one workload and its LLM profile.
type Client struct {
	//nolint:forbidigo // A socket on this computer, with long streams. New says what limits them.
	transport  *http.Transport
	workloadID string
	profile    string
}

// New returns a client that names the workload and profile in each request.
// Requests share a connection, and a new one is dialed once the server has closed it.
//
//nolint:forbidigo // The gateway limits waits in a stream. The dial, first write and a silent gateway have no limit.
func New(dial Dial, workloadID, profile string) *Client {
	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	//nolint:exhaustruct_v5 // Go's defaults, and no proxy from the environment.
	return &Client{workloadID: workloadID, profile: profile, transport: &http.Transport{
		Protocols:          &protocols,
		DisableCompression: true,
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
		return none, fmt.Errorf("send to the server: %w", err)
	}

	return port.ModelResponse{
		Status: response.StatusCode, Header: response.Header, Body: response.Body,
	}, nil
}
