// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmlink

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
)

// Client sends the model requests of one workload over its proxy's link to the server.
type Client struct {
	server http.RoundTripper
	log    *slog.Logger
	hung   func(context.Context)

	mutex sync.Mutex
	last  string // Why the last request didn't reach the server, or empty if it did.
}

// New returns a client that sends over server, which is the link's client for models. That one goes to the server's own
// address and shows the proxy's token, so a request names no workload and no profile. Log gets why requests don't reach
// the server, and hung is called once per request that sees the server stop answering.
func New(server http.RoundTripper, log *slog.Logger, hung func(context.Context)) *Client {
	return &Client{server: server, log: log, hung: hung, mutex: sync.Mutex{}, last: ""}
}

// Send posts message to the server. It never sends a request a second time, because the provider could count it twice.
func (c *Client) Send(
	ctx context.Context, host string, message io.Reader,
) (models.ModelResponse, io.ReadCloser, error) {
	var none models.ModelResponse

	body, closes := message.(io.ReadCloser)
	if !closes {
		body = io.NopCloser(message)
	}

	sent := &source{ReadCloser: body, failed: atomic.Bool{}}

	// The link decides where this goes, so only the URL's path counts.
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://afakt"+route, sent)
	if err != nil {
		return none, nil, fmt.Errorf("make the request to the server: %w", err)
	}

	request.Header.Set(contentTypeHeader, messageType)
	request.Header.Set(hostHeader, host)

	//nolint:bodyclose // The caller closes it.
	response, err := c.server.RoundTrip(request)
	if err != nil {
		return none, nil, fmt.Errorf("send to the server: %w", c.sendError(ctx, sent, err))
	}

	c.note(ctx, nil)

	return models.ModelResponse{Status: response.StatusCode, Header: response.Header}, &answerBody{
		ReadCloser: response.Body, ended: ctx.Err,
		hung: sync.OnceFunc(func() { c.hung(ctx) }),
	}, nil
}

func (c *Client) sendError(ctx context.Context, sent *source, err error) error {
	ended := ctx.Err()

	switch {
	case ended != nil:
		return fmt.Errorf("request ended: %w", ended)
	case sent.failed.Load():
		return err // The message couldn't be read, which says nothing about the server.
	case errors.Is(err, serverlink.ErrSilent):
		c.hung(ctx)

		return fmt.Errorf("%w: %w", models.ErrModelServerHung, err)
	case errors.Is(err, serverlink.ErrUnavailable):
		c.note(ctx, err)

		return fmt.Errorf("%w: %w", models.ErrModelServerUnreachable, err)
	}

	return err
}

// note logs why a request didn't reach the server. The guest can cause any number of requests, so the same reason again
// isn't logged.
func (c *Client) note(ctx context.Context, failed error) {
	reason := ""
	if failed != nil {
		reason = failed.Error()
	}

	c.mutex.Lock()
	defer c.mutex.Unlock()

	if reason != "" && reason != c.last {
		c.log.WarnContext(ctx, "model requests don't reach the server", "reason", failed)
	}

	c.last = reason
}

// source is the message as the link reads it, and notes that it couldn't be read.
type source struct {
	io.ReadCloser

	failed atomic.Bool
}

func (s *source) Read(data []byte) (int, error) {
	read, err := s.ReadCloser.Read(data)
	// The link closes the message itself when a request ends early.
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrClosedPipe) {
		s.failed.Store(true)
	}

	return read, err
}

type answerBody struct {
	io.ReadCloser

	ended func() error // Says why the request's context has ended, or nil.
	hung  func()
}

func (b *answerBody) Read(p []byte) (int, error) {
	read, err := b.ReadCloser.Read(p)
	if !errors.Is(err, serverlink.ErrSilent) {
		return read, err
	}

	ended := b.ended()
	if ended != nil {
		return read, ended
	}

	b.hung()

	return read, fmt.Errorf("%w: %w", models.ErrModelServerHung, err)
}
