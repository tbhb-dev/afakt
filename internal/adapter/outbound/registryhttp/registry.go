// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package registryhttp bounds registry downloads and classifies their errors.
package registryhttp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"syscall"
	"time"

	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry/remote/errcode"

	"go.tbhb.dev/afakt/internal/support/faults"
)

// ErrSilent marks a request that stopped receiving data.
var ErrSilent = faults.ErrSilent

var (
	_ error = syscall.Errno(0)
	_ error = (*fs.PathError)(nil)
)

// Classify says why a request failed, in fixed words. An error from the client
// repeats URLs, which can carry a signed token, and the registry's own words, so
// none of it is kept.
func Classify(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return errors.Join(ctx.Err())
	}

	var answer *errcode.ErrorResponse

	switch {
	case errors.Is(err, ErrSilent):
		return ErrSilent
	case errors.As(err, &answer):
		return statusError(answer.StatusCode)
	case errors.Is(err, errdef.ErrNotFound):
		return errdef.ErrNotFound
	case errors.Is(err, content.ErrMismatchedDigest):
		return content.ErrMismatchedDigest
	case errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, syscall.ECONNRESET):
		return io.ErrUnexpectedEOF
	}

	return transportFailure(err)
}

// transportFailure says why no answer arrived.
func transportFailure(err error) error {
	var (
		lookup   *net.DNSError
		untrust  *tls.CertificateVerificationError
		requests *url.Error
		network  net.Error
		local    *fs.PathError
	)

	switch {
	case errors.As(err, &lookup):
		return errors.New("the host name lookup failed") //nolint:err113 // Fixed words.
	case errors.Is(err, syscall.ECONNREFUSED):
		return syscall.ECONNREFUSED
	case errors.As(err, &untrust):
		return errors.New("the TLS certificate isn't trusted") //nolint:err113 // Fixed words.
	// Before the network: the system's error inside also passes for a net.Error.
	case errors.As(err, &local):
		return local
	case errors.As(err, &requests), errors.As(err, &network):
		return errors.New("the connection failed") //nolint:err113 // Fixed words.
	}

	return errors.New("the registry sent an unexpected response") //nolint:err113 // Fixed words.
}

func statusError(status int) error {
	hint := ""
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		hint = ": only public images work"
	}

	//nolint:err113 // Fixed words.
	return fmt.Errorf("the registry answered %d %s%s", status, http.StatusText(status), hint)
}

// Unreachable reports whether err means that no registry answered.
func Unreachable(ctx context.Context, err error) bool {
	var (
		answer   *errcode.ErrorResponse
		requests *url.Error
	)

	switch {
	case ctx.Err() != nil:
		return false
	case errors.As(err, &answer):
		return answer.StatusCode >= http.StatusInternalServerError
	}

	return errors.Is(err, ErrSilent) || errors.As(err, &requests)
}

// Transport fails a request when no byte of its answer arrives for limit. A slow
// transfer goes on for as long as bytes keep coming.
type Transport struct {
	Base  http.RoundTripper
	Limit time.Duration
}

// RoundTrip watches the response until the caller closes it.
func (s *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithCancelCause(req.Context())
	timer := time.AfterFunc(s.Limit, func() { cancel(ErrSilent) })

	resp, err := s.Base.RoundTrip(req.Clone(ctx))
	if err != nil {
		timer.Stop()

		if errors.Is(context.Cause(ctx), ErrSilent) {
			err = ErrSilent
		}

		cancel(nil)

		return nil, err
	}

	timer.Reset(s.Limit)
	resp.Body = &watched{body: resp.Body, ctx: ctx, cancel: cancel, timer: timer, limit: s.Limit}

	return resp, nil
}

type watched struct {
	body   io.ReadCloser
	ctx    context.Context //nolint:containedctx // It lives as long as the body.
	cancel context.CancelCauseFunc
	timer  *time.Timer
	limit  time.Duration
}

func (w *watched) Read(data []byte) (int, error) {
	count, err := w.body.Read(data)
	if count > 0 {
		w.timer.Reset(w.limit)
	}

	if err != nil && errors.Is(context.Cause(w.ctx), ErrSilent) {
		err = ErrSilent
	}

	return count, err
}

func (w *watched) Close() error {
	w.timer.Stop()
	defer w.cancel(nil)

	return errors.Join(w.body.Close())
}
