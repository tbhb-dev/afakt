// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package registryhttp_test

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"testing"

	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry/remote/errcode"

	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/platform/registryhttp"
)

const (
	bearerToken  = "Bearer tok"
	registryHost = "ghcr.io"
	vendorWord   = "vendor"
)

var (
	errSecretToken = errors.New("https://user:secret@example.com/token")
	errVendor      = errors.New("vendor details that must not leak")

	_ error = (*fs.PathError)(nil)
	_ error = syscall.Errno(0)
	_ error = (*net.DNSError)(nil)
	_ error = (*tls.CertificateVerificationError)(nil)
	_ error = (*url.Error)(nil)
	_ error = (*errcode.ErrorResponse)(nil)
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type timeoutError struct{}

func (timeoutError) Error() string   { return "timed out" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

func statusResponse(code int) *errcode.ErrorResponse {
	return &errcode.ErrorResponse{
		Method:     http.MethodGet,
		URL:        nil,
		StatusCode: code,
		Errors:     nil,
	}
}

type classifyCase struct {
	name     string
	canceled bool
	err      error
	wantIs   error
	wantMsg  string
	notMsg   string
}

func assertClassify(t *testing.T, got error, want classifyCase) {
	t.Helper()

	if want.wantIs != nil && !errors.Is(got, want.wantIs) {
		t.Fatalf("Classify() = %v, want errors.Is %v", got, want.wantIs)
	}

	if want.wantMsg != "" && !strings.Contains(got.Error(), want.wantMsg) {
		t.Fatalf("Classify() = %q, want substring %q", got.Error(), want.wantMsg)
	}

	if want.notMsg != "" && strings.Contains(got.Error(), want.notMsg) {
		t.Fatalf("Classify() = %q, leaked %q", got.Error(), want.notMsg)
	}
}

func TestClassify(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	canceled, cancel := context.WithCancel(ctx)
	cancel()

	localErr := &fs.PathError{Op: "open", Path: "/tmp/blob", Err: syscall.ENOENT}
	dnsErr := &net.DNSError{
		UnwrapErr:   nil,
		Err:         "no such host",
		Name:        "secret.example.com",
		Server:      "",
		IsTimeout:   false,
		IsTemporary: false,
		IsNotFound:  true,
	}
	tlsErr := &tls.CertificateVerificationError{UnverifiedCertificates: nil, Err: errVendor}
	urlErr := &url.Error{Op: "Get", URL: errSecretToken.Error(), Err: errVendor}

	for _, test := range []classifyCase{
		{"canceled context", true, errVendor, context.Canceled, "", vendorWord},
		{"silent", false, faults.ErrSilent, faults.ErrSilent, "", ""},
		{"origin", false, registryhttp.ErrOrigin, registryhttp.ErrOrigin, "", ""},
		{"unauthorized", false, statusResponse(http.StatusUnauthorized), registryhttp.ErrRefused, "401 Unauthorized", ""},
		{"forbidden", false, statusResponse(http.StatusForbidden), registryhttp.ErrRefused, "403 Forbidden", ""},
		{"not found status", false, statusResponse(http.StatusNotFound), nil, "404 Not Found", ""},
		{"not found errdef", false, errdef.ErrNotFound, errdef.ErrNotFound, "", ""},
		{"mismatched digest", false, content.ErrMismatchedDigest, content.ErrMismatchedDigest, "", ""},
		{"unexpected eof", false, io.ErrUnexpectedEOF, io.ErrUnexpectedEOF, "", ""},
		{"conn reset", false, syscall.ECONNRESET, io.ErrUnexpectedEOF, "", ""},
		{"dns", false, dnsErr, nil, "the host name lookup failed", "secret.example.com"},
		{"conn refused", false, syscall.ECONNREFUSED, syscall.ECONNREFUSED, "", ""},
		{"tls untrusted", false, tlsErr, nil, "the TLS certificate isn't trusted", vendorWord},
		{"local path error", false, localErr, localErr, "", ""},
		{"url error", false, urlErr, nil, "the connection failed", "secret"},
		{"net error", false, timeoutError{}, nil, "the connection failed", ""},
		{"unknown", false, errVendor, nil, "the registry sent an unexpected response", vendorWord},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			callCtx := ctx
			if test.canceled {
				callCtx = canceled
			}

			assertClassify(t, registryhttp.Classify(callCtx, test.err), test)
		})
	}

	got := registryhttp.Classify(ctx, statusResponse(http.StatusInternalServerError))
	if errors.Is(got, registryhttp.ErrRefused) {
		t.Fatalf("500 error unexpectedly matched ErrRefused: %v", got)
	}
}

func TestUnreachable(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	canceled, cancel := context.WithCancel(ctx)
	cancel()

	urlErr := &url.Error{Op: "Get", URL: "https://ghcr.io", Err: errVendor}

	for _, test := range []struct {
		name     string
		canceled bool
		err      error
		want     bool
	}{
		{"canceled context", true, faults.ErrSilent, false},
		{"origin", false, registryhttp.ErrOrigin, false},
		{"500", false, statusResponse(http.StatusInternalServerError), true},
		{"503", false, statusResponse(http.StatusServiceUnavailable), true},
		{"408", false, statusResponse(http.StatusRequestTimeout), true},
		{"429", false, statusResponse(http.StatusTooManyRequests), true},
		{"401", false, statusResponse(http.StatusUnauthorized), false},
		{"404", false, statusResponse(http.StatusNotFound), false},
		{"silent", false, faults.ErrSilent, true},
		{"url error", false, urlErr, true},
		{"not found errdef", false, errdef.ErrNotFound, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			callCtx := ctx
			if test.canceled {
				callCtx = canceled
			}

			if got := registryhttp.Unreachable(callCtx, test.err); got != test.want {
				t.Fatalf("Unreachable() = %t, want %t", got, test.want)
			}
		})
	}
}

type signInCase struct {
	name      string
	host      string
	targetURL string
	auth      string
	baseErr   error
	wantCalls int
	wantErr   error
}

func sendSignIn(t *testing.T, test signInCase) {
	t.Helper()

	calls := 0
	transport := &registryhttp.SignIn{
		Host: test.host,
		Base: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			calls++

			if test.baseErr != nil {
				return nil, test.baseErr
			}

			resp := new(http.Response)
			resp.StatusCode = http.StatusOK

			return resp, nil
		}),
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, test.targetURL, nil)
	if err != nil || req == nil {
		t.Fatalf("NewRequestWithContext() = %v, %v", req, err)

		return
	}

	if test.auth != "" {
		req.Header.Set("Authorization", test.auth)
	}

	resp, err := transport.RoundTrip(req)
	if resp != nil && resp.Body != nil {
		_ = resp.Body.Close()
	}

	if calls != test.wantCalls {
		t.Fatalf("base called %d times, want %d", calls, test.wantCalls)
	}

	if !errors.Is(err, test.wantErr) {
		t.Fatalf("RoundTrip() err = %v, want errors.Is %v", err, test.wantErr)
	}
}

func TestSignIn(t *testing.T) {
	t.Parallel()

	for _, test := range []signInCase{
		{"matching host", registryHost, "https://GHCR.IO:443/v2/", bearerToken, nil, 1, nil},
		{"matching host with port", "ghcr.io:443", "https://ghcr.io/v2/", bearerToken, nil, 1, nil},
		{"custom port matches", "ghcr.io:8443", "https://ghcr.io:8443/v2/", bearerToken, nil, 1, nil},
		{"different host refused", registryHost, "https://other.example/blob", bearerToken, nil, 0, registryhttp.ErrOrigin},
		{"http scheme refused", registryHost, "http://ghcr.io/v2/", bearerToken, nil, 0, registryhttp.ErrOrigin},
		{"different port refused", registryHost, "https://ghcr.io:8443/v2/", bearerToken, nil, 0, registryhttp.ErrOrigin},
		{"anonymous to storage allowed", registryHost, "http://storage.example/blob", "", nil, 1, nil},
		{"base error propagated", registryHost, "https://ghcr.io/v2/", bearerToken, errVendor, 1, errVendor},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			sendSignIn(t, test)
		})
	}
}
