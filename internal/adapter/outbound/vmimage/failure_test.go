// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmimage //nolint:testpackage // The failure words and the meter are unexported.

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry/remote/errcode"

	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
)

const quickLimit = 300 * time.Millisecond

var (
	errRaw = errors.New("hunter2") // What the registry or the client said.

	_ error = (*fs.PathError)(nil)
	_ error = (*url.Error)(nil)
	_ error = (*errcode.ErrorResponse)(nil)
	_ error = (*net.DNSError)(nil)
	_ error = (*tls.CertificateVerificationError)(nil)
)

// wrap adds a URL with a token, as a client's error does.
func wrap(err error) error {
	return &url.Error{Op: "Get", URL: "https://registry.invalid/?token=hunter2", Err: err}
}

func answer(status int) error {
	response, signed := new(errcode.ErrorResponse), new(url.URL)
	signed.RawQuery = "token=hunter2"
	response.URL, response.StatusCode = signed, status

	return response
}

func TestClassify(t *testing.T) {
	t.Parallel()

	const failed = "the connection failed"

	for _, test := range []struct {
		err         error
		want        string
		unreachable bool
	}{
		{wrap(registryhttp.ErrSilent), registryhttp.ErrSilent.Error(), true},
		{answer(http.StatusForbidden), "403 Forbidden: only public images work", false},
		{answer(http.StatusBadGateway), "the registry answered 502 Bad Gateway", true},
		{errdef.ErrNotFound, "not found", false},
		{content.ErrMismatchedDigest, ErrMismatch.Error(), false},
		{io.ErrUnexpectedEOF, ErrShort.Error(), false},
		{wrap(new(net.DNSError)), "the host name lookup failed", true},
		{wrap(syscall.ECONNREFUSED), "connection refused", true},
		{wrap(new(tls.CertificateVerificationError)), "certificate isn't trusted", true},
		{wrap(errRaw), failed, true},
		{&fs.PathError{Op: "write", Path: "entry", Err: syscall.ENOSPC}, "write entry: no space", false},
		{errRaw, "an unexpected response", false},
	} {
		got := classify(t.Context(), test.err).Error()
		if !strings.HasSuffix(got, test.want) && !strings.HasPrefix(got, test.want) ||
			strings.Contains(got, "hunter2") || strings.Contains(got, "unsupported") {
			t.Errorf("%v: %q, want %q", test.err, got, test.want)
		}

		if registryhttp.Unreachable(t.Context(), test.err) != test.unreachable {
			t.Errorf("%v: unreachable is not %t", test.err, test.unreachable)
		}
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := classify(ctx, wrap(registryhttp.ErrSilent))
	if !errors.Is(err, context.Canceled) ||
		registryhttp.Unreachable(ctx, wrap(registryhttp.ErrSilent)) {
		t.Errorf("cancelled: %v", err)
	}
}

// fetch reads the whole answer of a server through the silence limit.
func fetch(ctx context.Context, t *testing.T, handler http.HandlerFunc) (string, error) {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client := new(http.Client)
	client.Transport = &registryhttp.Transport{Base: server.Client().Transport, Limit: quickLimit}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", errors.Join(err)
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)

	return string(data), errors.Join(err)
}

// send writes data at once.
func send(writer http.ResponseWriter, data string) {
	_, _ = io.WriteString(writer, data)
	_ = http.NewResponseController(writer).Flush()
}

func TestSilence(t *testing.T) {
	t.Parallel()

	// The whole takes several limits, and each pause is well under one.
	got, err := fetch(t.Context(), t, func(writer http.ResponseWriter, _ *http.Request) {
		for range 8 {
			time.Sleep(quickLimit / 3)
			send(writer, "x")
		}
	})
	if err != nil || got != "xxxxxxxx" {
		t.Fatalf("slow: %q, %v", got, err)
	}

	for name, first := range map[string]string{"before the answer": "", "in the body": "x"} {
		_, err = fetch(t.Context(), t, func(writer http.ResponseWriter, req *http.Request) {
			if first != "" {
				send(writer, first)
			}

			<-req.Context().Done()
		})
		if !errors.Is(err, registryhttp.ErrSilent) {
			t.Fatalf("%s: %v", name, err)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), quickLimit/3)
	defer cancel()

	_, err = fetch(ctx, t, func(_ http.ResponseWriter, req *http.Request) {
		<-req.Context().Done()
	})
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, registryhttp.ErrSilent) {
		t.Fatalf("cancelled: %v", err)
	}
}

// Two images share one line.
func TestProgress(t *testing.T) {
	t.Parallel()

	var (
		out  bytes.Buffer
		line Progress
	)

	line.Out = &out
	first := &meter{line: &line, total: 0, done: 0}
	second := &meter{line: &line, total: 0, done: 0}
	source := io.MultiReader(strings.NewReader("sizes"), iotest.ErrReader(wrap(errRaw)))
	body := &transfer{ctx: t.Context(), body: io.NopCloser(source), meter: first}

	// Nothing is written before the size of an image is known.
	first.move(1, true)
	line.Finish()
	first.begin(2e6)

	_, err := io.ReadAll(body)
	if err == nil || strings.Contains(err.Error(), "hunter2") || body.Close() != nil {
		t.Fatalf("transfer: %v", err)
	}

	want := "\rFetching images: 0.0 of 2.0 MB"
	if out.String() != want {
		t.Fatalf("progress at the failure: %q", out.String())
	}

	second.begin(4e6)
	second.move(1e6, false)
	first.move(2e6, true) // Too soon after the last time to redraw.
	line.Finish()

	want += "\rFetching images: 3.0 of 6.0 MB\n"
	if out.String() != want {
		t.Fatalf("progress: %q, want %q", out.String(), want)
	}
}

// No manifest names a layer that's too large, or belongs to two images.
func FuzzBundleLayer(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		layer, found := bundleLayer(
			data,
			content.NewDescriptorFromBytes("", []byte("image")).Digest,
		)
		_, other := bundleLayer(data, content.NewDescriptorFromBytes("", []byte("other")).Digest)

		if found && (other || layer.Size < 0 || layer.Size > 1<<20 ||
			!validDigest.MatchString(layer.Digest.String())) {
			t.Fatalf("accepted %+v", layer)
		}
	})
}
