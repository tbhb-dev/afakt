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
	"strings"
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
	// ErrRefused means that the registry wants a sign-in, or refuses the one it got.
	ErrRefused = errors.New("only public images work")
	// ErrOrigin means that a request would have taken the sign-in to another
	// address than the registry's.
	ErrOrigin = errors.New("the registry asked for the sign-in at another address")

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
	case errors.Is(err, ErrOrigin):
		return ErrOrigin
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
	//nolint:err113 // Fixed words.
	err := fmt.Errorf("the registry answered %d %s", status, http.StatusText(status))
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return fmt.Errorf("%w: %w", err, ErrRefused)
	}

	return err
}

// Unreachable reports whether err means that no registry answered.
func Unreachable(ctx context.Context, err error) bool {
	var (
		answer   *errcode.ErrorResponse
		requests *url.Error
	)

	switch {
	case ctx.Err() != nil, errors.Is(err, ErrOrigin):
		return false
	case errors.As(err, &answer):
		return answer.StatusCode >= http.StatusInternalServerError
	}

	return errors.Is(err, ErrSilent) || errors.As(err, &requests)
}

// SignIn keeps the sign-in at one registry. It refuses a request with an
// Authorization header to anywhere but Host, over HTTPS and on its port. Other
// requests, such as those to the registry's storage, go anywhere.
type SignIn struct {
	Base http.RoundTripper
	Host string // With a port, unless it's 443.
}

// RoundTrip fails with ErrOrigin before anything of a refused request leaves.
func (s *SignIn) RoundTrip(req *http.Request) (*http.Response, error) {
	home := req.URL.Scheme == "https" && address(req.URL.Host) == address(s.Host)
	if req.Header.Get("Authorization") != "" && !home {
		return nil, ErrOrigin
	}

	resp, err := s.Base.RoundTrip(req)

	return resp, errors.Join(err)
}

func address(host string) string { return strings.ToLower(strings.TrimSuffix(host, ":443")) }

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
