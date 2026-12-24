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

	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry/remote/errcode"

	"go.tbhb.dev/afakt/internal/support/faults"
)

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
	case errors.Is(err, faults.ErrSilent):
		return faults.ErrSilent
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

// Unreachable reports whether err means that no registry answered, or that it
// can't serve anyone right now.
func Unreachable(ctx context.Context, err error) bool {
	var (
		answer   *errcode.ErrorResponse
		requests *url.Error
	)

	switch {
	case ctx.Err() != nil:
		return false
	case errors.As(err, &answer):
		return answer.StatusCode >= http.StatusInternalServerError ||
			answer.StatusCode == http.StatusRequestTimeout ||
			answer.StatusCode == http.StatusTooManyRequests
	}

	return errors.Is(err, faults.ErrSilent) || errors.As(err, &requests)
}
