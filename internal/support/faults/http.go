// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"
)

var (
	// ErrSilent means that a connection was open, but no data came. It doesn't say that the limit of a call has passed.
	ErrSilent = errors.New("no data arrived within the time limit")
	// ErrOutside means that nothing limits a request, because neither Call nor Retry made it.
	ErrOutside = errors.New("a request ran outside a call with limits")
)

// NewHTTPClient returns a client for requests inside Call or Retry, which set the deadline. It refuses any other with
// ErrOutside. A request fails with ErrSilent if no byte of its answer arrives for silence, and a slow transfer goes on
// for as long as bytes keep coming.
//
// A nil base has Go's defaults, but asks for no compression, so that digests and ranges fit the bytes as they're
// stored.
//
//nolint:forbidigo // The one place that makes a client.
func NewHTTPClient(base http.RoundTripper, silence time.Duration) *http.Client {
	if base == nil {
		standard := http.DefaultTransport.(*http.Transport).Clone() //nolint:errcheck,forcetypeassert // The standard type.
		standard.DisableCompression = true
		base = standard
	}

	client := new(http.Client)
	client.Transport = &transport{base: base, silence: silence}

	return client
}

type transport struct {
	base    http.RoundTripper
	silence time.Duration
}

// RoundTrip watches the response until the caller closes it.
func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Context().Value(insideKey{}) == nil {
		// A transport closes the body of every request, even of one that it doesn't send.
		if req.Body != nil {
			_ = req.Body.Close()
		}

		return nil, ErrOutside
	}

	ctx, cancel := context.WithCancelCause(req.Context())
	timer := time.AfterFunc(t.silence, func() { cancel(ErrSilent) })

	resp, err := t.base.RoundTrip(req.Clone(ctx))
	if err != nil {
		timer.Stop()

		if errors.Is(context.Cause(ctx), ErrSilent) {
			err = ErrSilent
		}

		cancel(nil)

		return nil, err
	}

	timer.Reset(t.silence)
	resp.Body = &watched{
		body:    resp.Body,
		ctx:     ctx,
		cancel:  cancel,
		timer:   timer,
		silence: t.silence,
	}

	return resp, nil
}

type watched struct {
	body    io.ReadCloser
	ctx     context.Context //nolint:containedctx // It lives as long as the body.
	cancel  context.CancelCauseFunc
	timer   *time.Timer
	silence time.Duration
}

func (w *watched) Read(data []byte) (int, error) {
	count, err := w.body.Read(data)
	if count > 0 {
		w.timer.Reset(w.silence)
	}

	if err != nil && errors.Is(context.Cause(w.ctx), ErrSilent) {
		err = ErrSilent
	}

	return count, err
}

func (w *watched) Close() error {
	w.timer.Stop()
	defer w.cancel(nil)

	return w.body.Close() //nolint:wrapcheck // As a body does.
}
