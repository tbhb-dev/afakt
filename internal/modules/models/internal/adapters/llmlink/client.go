// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmlink

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
)

// Client sends the model requests of one workload over its proxy's link to the server.
type Client struct {
	server http.RoundTripper
	log    *slog.Logger
}

// New returns a client that sends over server, which is the link's client for models. That one goes to the server's own
// address and shows the proxy's token, so a request names no workload and no profile. Log records each request's outcome.
func New(server http.RoundTripper, log *slog.Logger) *Client {
	return &Client{server: server, log: log}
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

	const traceBytes, spanBytes = 16, 8

	traceID := randomID(traceBytes)
	request.Header.Set("Traceparent", "00-"+traceID+"-"+randomID(spanBytes)+"-01")

	log := c.log.With("trace_id", traceID)
	hung := func() { reportTimeout(ctx, log) }
	//nolint:bodyclose // The caller closes it.
	response, err := c.server.RoundTrip(request)
	if err != nil {
		record(ctx, log, 0, err)

		return none, nil, fmt.Errorf("send to the server: %w", sendError(ctx, sent, err, hung))
	}

	return models.ModelResponse{Status: response.StatusCode, Header: response.Header}, &answerBody{
		ReadCloser: response.Body, ended: ctx.Err, hung: sync.OnceFunc(hung),
		finish: func(err error) { record(ctx, log, response.StatusCode, err) },
		logged: sync.Once{},
	}, nil
}

func sendError(ctx context.Context, sent *source, err error, hung func()) error {
	ended := ctx.Err()

	switch {
	case ended != nil:
		return fmt.Errorf("request ended: %w", ended)
	case sent.failed.Load():
		return err // The message couldn't be read, which says nothing about the server.
	case errors.Is(err, serverlink.ErrSilent):
		hung()

		return fmt.Errorf("%w: %w", models.ErrModelServerHung, err)
	case errors.Is(err, serverlink.ErrUnavailable):
		return fmt.Errorf("%w: %w", models.ErrModelServerUnreachable, err)
	}

	return err
}

func record(ctx context.Context, log *slog.Logger, status int, err error) {
	outcome := "ok"

	failed := err != nil && !errors.Is(err, io.EOF)
	if failed && ctx.Err() != nil {
		outcome = "cancelled"
	} else if failed || status >= http.StatusBadRequest {
		outcome = "failed"
	}

	log.InfoContext(ctx, "model request", "status", status, "outcome", outcome)
}

func randomID(size int) string {
	id := make([]byte, size)
	for !slices.ContainsFunc(id, func(b byte) bool { return b != 0 }) {
		_, _ = rand.Read(id)
	}

	return hex.EncodeToString(id)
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

	ended  func() error // Says why the request's context has ended, or nil.
	hung   func()
	finish func(error)
	logged sync.Once
}

func (b *answerBody) Read(p []byte) (int, error) {
	read, err := b.ReadCloser.Read(p)
	if err != nil {
		b.logged.Do(func() { b.finish(err) })
	}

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

func (b *answerBody) Close() error {
	err := b.ReadCloser.Close()
	b.logged.Do(func() { b.finish(err) })

	return err
}
