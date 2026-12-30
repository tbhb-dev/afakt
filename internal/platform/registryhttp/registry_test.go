// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package registryhttp_test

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
	"os"
	"strings"
	"syscall"
	"testing"

	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry/remote/errcode"

	"go.tbhb.dev/afakt/internal/platform/faults"
	"go.tbhb.dev/afakt/internal/platform/registryhttp"
)

// signed stands for a URL with a token, which no result may repeat.
const (
	signed = "https://storage.example/blob?token=sig"
	home   = "registry.example"
)

var errRaw = errors.New("raw words of " + signed)

// Tells the errortype analyzer which of these errors are pointers.
var (
	_ error = (*url.Error)(nil)
	_ error = (*errcode.ErrorResponse)(nil)
	_ error = (*net.DNSError)(nil)
	_ error = (*tls.CertificateVerificationError)(nil)
	_ error = (*fs.PathError)(nil)
	_ error = syscall.Errno(0)
)

// requested returns err as the HTTP client reports it.
func requested(err error) error { return &url.Error{Op: "Get", URL: signed, Err: err} }

// answered returns the error for an answer of the registry with this status.
func answered(status int) error {
	answer := new(errcode.ErrorResponse)
	answer.Method, answer.StatusCode = http.MethodGet, status
	answer.URL = new(url.URL)
	answer.URL.Scheme, answer.URL.Host, answer.URL.RawQuery = "https", "storage.example", "token=sig"

	return answer
}

// classified is an error of the client, the words of its result, and the errors that the
// result is.
type classified struct {
	err   error
	words string
	is    []error
}

func classifications() []classified {
	local := &fs.PathError{Op: "open", Path: "cache", Err: syscall.EACCES}

	return []classified{
		{requested(faults.ErrSilent), faults.ErrSilent.Error(), []error{faults.ErrSilent}},
		{
			requested(registryhttp.ErrOrigin), registryhttp.ErrOrigin.Error(),
			[]error{registryhttp.ErrOrigin},
		},
		{
			answered(http.StatusUnauthorized), "the registry answered 401 Unauthorized: " +
				registryhttp.ErrRefused.Error(), []error{registryhttp.ErrRefused},
		},
		{
			answered(http.StatusForbidden), "the registry answered 403 Forbidden: " +
				registryhttp.ErrRefused.Error(), []error{registryhttp.ErrRefused},
		},
		{answered(http.StatusNotFound), "the registry answered 404 Not Found", nil},
		{
			fmt.Errorf("%s: %w", signed, errdef.ErrNotFound), errdef.ErrNotFound.Error(),
			[]error{errdef.ErrNotFound},
		},
		{
			fmt.Errorf("%s: %w", signed, content.ErrMismatchedDigest),
			content.ErrMismatchedDigest.Error(),
			[]error{content.ErrMismatchedDigest},
		},
		{
			requested(io.ErrUnexpectedEOF), io.ErrUnexpectedEOF.Error(),
			[]error{io.ErrUnexpectedEOF},
		},
		{requested(syscall.ECONNRESET), "unexpected EOF", []error{io.ErrUnexpectedEOF}},
		{
			requested(new(net.DNSError)),
			"the host name lookup failed", nil,
		},
		{
			requested(os.NewSyscallError("connect", syscall.ECONNREFUSED)),
			syscall.ECONNREFUSED.Error(),
			[]error{syscall.ECONNREFUSED},
		},
		{
			requested(&tls.CertificateVerificationError{UnverifiedCertificates: nil, Err: errRaw}),
			"the TLS certificate isn't trusted", nil,
		},
		{requested(local), local.Error(), []error{local}},
		{requested(errRaw), "the connection failed", nil},
		{errRaw, "the registry sent an unexpected response", nil},
	}
}

func TestClassify(t *testing.T) {
	t.Parallel()

	for _, test := range classifications() {
		got := registryhttp.Classify(t.Context(), test.err)
		if got == nil || got.Error() != test.words || strings.Contains(got.Error(), "token") {
			t.Errorf("%v: got %v, want %s", test.err, got, test.words)
		}

		for _, is := range test.is {
			if !errors.Is(got, is) {
				t.Errorf("%v: %v isn't %v", test.err, got, is)
			}
		}
	}
}

// A request whose caller has left says only that.
func TestClassifyAfterEnd(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	got := registryhttp.Classify(ctx, errRaw)
	if !errors.Is(got, context.Canceled) || errors.Is(got, errRaw) {
		t.Errorf("got %v", got)
	}

	if registryhttp.Unreachable(ctx, faults.ErrSilent) {
		t.Error("a registry is unreachable for a caller that left")
	}
}

func TestUnreachable(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		err  error
		want bool
	}{
		{answered(http.StatusInternalServerError), true},
		{answered(http.StatusBadGateway), true},
		{answered(http.StatusRequestTimeout), true},
		{answered(http.StatusTooManyRequests), true},
		{answered(http.StatusNotFound), false},
		{answered(http.StatusUnauthorized), false},
		{faults.ErrSilent, true},
		{requested(errRaw), true},
		{requested(registryhttp.ErrOrigin), false},
		{errRaw, false},
	} {
		if got := registryhttp.Unreachable(t.Context(), test.err); got != test.want {
			t.Errorf("%v: %t", test.err, got)
		}
	}
}

// sent records the addresses of the requests that leave.
type sent struct {
	to  []string
	err error
}

func (s *sent) RoundTrip(req *http.Request) (*http.Response, error) {
	s.to = append(s.to, req.URL.String())

	response := new(http.Response)
	response.StatusCode, response.Body = http.StatusNoContent, http.NoBody

	return response, s.err
}

// A request with the sign-in goes only to the registry, over HTTPS and on its port.
func TestSignIn(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		host, address string
		signed, sends bool
	}{
		{home, "https://registry.example/v2/", true, true},
		{home, "https://Registry.Example:443/v2/", true, true},
		{"registry.example:443", "https://registry.example/v2/", true, true},
		{"registry.example:5000", "https://registry.example:5000/v2/", true, true},
		{home, "http://registry.example/v2/", true, false},
		{home, "https://registry.example:5000/v2/", true, false},
		{home, "https://storage.example/blob", true, false},
		{home, "https://storage.example/blob", false, true},
	} {
		base := &sent{to: nil, err: nil}

		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, test.address, nil)
		if err != nil || request == nil {
			t.Fatal(err)

			return // for nilaway, which doesn't see that Fatal ends the test
		}

		if test.signed {
			request.Header.Set("Authorization", "Bearer secret")
		}

		response, err := (&registryhttp.SignIn{Base: base, Host: test.host}).RoundTrip(request)
		if response != nil {
			_ = response.Body.Close()
		}

		refused := errors.Is(err, registryhttp.ErrOrigin)
		if refused == test.sends || (len(base.to) == 1) != test.sends ||
			(response != nil) != test.sends {
			t.Errorf("%s to %s: sent %v, %v", test.host, test.address, base.to, err)
		}
	}
}

// What the transport under it reports comes back.
func TestSignInPassesError(t *testing.T) {
	t.Parallel()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, signed, nil)
	if err != nil || request == nil {
		t.Fatal(err)

		return // for nilaway, as above
	}

	sign := &registryhttp.SignIn{Base: &sent{to: nil, err: errRaw}, Host: home}

	response, err := sign.RoundTrip(request)
	if response != nil {
		_ = response.Body.Close()
	}

	if !errors.Is(err, errRaw) {
		t.Errorf("got %v", err)
	}
}
