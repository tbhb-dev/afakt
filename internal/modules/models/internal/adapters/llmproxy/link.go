// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmproxy

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/modules/models"
)

// ServerLink streams the harness's HTTP messages to the server on the private link socket.
type ServerLink struct {
	transport *http.Transport
	id        string
	profile   string
}

// NewLink makes the HTTP/2 client for one workload and profile.
func NewLink(id, profile string, dial func(context.Context) (net.Conn, error)) *ServerLink {
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)

	const pingAfter, linkTimeout = 15 * time.Second, 30 * time.Second

	transport := new(
		http.Transport,
	) //nolint:forbidigo // The server receives streaming HTTP on a Unix socket.
	transport.Protocols = protocols
	transport.DisableCompression = true
	transport.HTTP2 = new(http.HTTP2Config)
	transport.HTTP2.SendPingTimeout = pingAfter
	transport.HTTP2.PingTimeout = linkTimeout
	transport.HTTP2.WriteByteTimeout = linkTimeout
	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		conn, err := dial(ctx)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", models.ErrModelServerUnreachable, err)
		}

		return conn, nil
	}

	return &ServerLink{transport: transport, id: id, profile: profile}
}

// Send forwards message and returns the server's streaming response.
func (l *ServerLink) Send(
	ctx context.Context, host string, message io.Reader,
) (models.ModelResponse, io.ReadCloser, error) {
	var none models.ModelResponse

	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		"http://afakt/v1/llm/requests",
		message,
	)
	if err != nil {
		return none, nil, fmt.Errorf("build the server request: %w", err)
	}

	request.Header.Set("Content-Type", "message/http")
	request.Header.Set("X-Forwarded-Host", host)
	request.Header.Set("Afakt-Workload-Id", l.id)
	request.Header.Set("Afakt-Profile", l.profile)

	response, err := l.transport.RoundTrip(
		request,
	) //nolint:bodyclose // The model connection closes the stream.
	if err != nil {
		return none, nil, fmt.Errorf("send the model request: %w", err)
	}

	return models.ModelResponse{
		Status: response.StatusCode,
		Header: response.Header,
	}, response.Body, nil
}
