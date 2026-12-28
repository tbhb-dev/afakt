// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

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
	"net/url"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/errdef"
	"oras.land/oras-go/v2/registry/remote/errcode"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/registryhttp"
	"go.tbhb.dev/afakt/internal/support/faults"
)

var (
	errRaw = errors.New("hunter2") // What the registry or the client said.

	_ error = (*fs.PathError)(nil)
	_ error = (*url.Error)(nil)
	_ error = (*errcode.ErrorResponse)(nil)
	_ error = (*net.DNSError)(nil)
	_ error = (*tls.CertificateVerificationError)(nil)
	_ error = syscall.Errno(0)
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
		{wrap(faults.ErrSilent), faults.ErrSilent.Error(), true},
		{answer(http.StatusForbidden), "403 Forbidden: only public images and afakt's private image work", false},
		{wrap(registryhttp.ErrOrigin), registryhttp.ErrOrigin.Error(), false},
		{answer(http.StatusBadGateway), "the registry answered 502 Bad Gateway", true},
		{answer(http.StatusRequestTimeout), "408 Request Timeout", true},
		{answer(http.StatusTooManyRequests), "429 Too Many Requests", true},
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

	err := classify(ctx, wrap(faults.ErrSilent))
	if !errors.Is(err, context.Canceled) ||
		registryhttp.Unreachable(ctx, wrap(faults.ErrSilent)) {
		t.Errorf("cancelled: %v", err)
	}
}

// Two images share one line.
func TestProgress(t *testing.T) {
	t.Parallel()

	var (
		out  bytes.Buffer
		line Progress
	)

	line.Out, line.Redraw = &out, true
	first := &meter{line: &line, total: 0, done: 0}
	second := &meter{line: &line, total: 0, done: 0}
	source := io.MultiReader(strings.NewReader("sizes"), iotest.ErrReader(wrap(errRaw)))
	body := &transfer{t.Context(), io.NopCloser(source), "ghcr.io", first}

	new(Progress).Say("nobody reads this")

	// Without a size, only what Say gets is written.
	line.Say("server")
	first.move(1, true)
	line.Finish()
	first.begin(2e6)

	_, err := io.ReadAll(body)
	if err == nil || strings.Contains(err.Error(), "hunter2") || body.Close() != nil {
		t.Fatalf("transfer: %v", err)
	}

	want := "server\n\rFetching images: 0.0 of 2.0 MB"
	if out.String() != want {
		t.Fatalf("progress at the failure: %q", out.String())
	}

	line.Say("server") // Below the line that's there.
	second.begin(4e6)
	second.move(1e6, false)
	first.move(2e6, true) // Too soon after the last time to redraw.
	line.Finish()

	want += "\nserver\n\rFetching images: 3.0 of 6.0 MB\n"
	if out.String() != want {
		t.Fatalf("progress: %q, want %q", out.String(), want)
	}
}

// Without a person to watch, nothing gets overwritten: a download is one whole line when
// bytes first arrive, and one at its end, whatever else happens in between.
func TestWholeLines(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		var (
			out     strings.Builder
			line    Progress
			arrived bool
		)

		line.Out = &out
		part := &meter{line: &line, total: 0, done: 0}
		part.begin(100e6)

		for range rapid.IntRange(0, 8).Draw(trial, "steps") {
			if !line.drawn.IsZero() {
				line.drawn = line.drawn.Add(-time.Hour) // A redraw would be due.
			}

			if rapid.Bool().Draw(trial, "say") {
				line.Say("server")
			} else {
				came := rapid.Bool().Draw(trial, "arrived")
				part.move(rapid.Int64Range(0, 100e6).Draw(trial, "done"), came)
				arrived = arrived || came
			}

			checkLines(trial, out.String(), map[bool]int{false: 0, true: 1}[arrived])
		}

		line.Finish()
		checkLines(trial, out.String(), map[bool]int{false: 0, true: 2}[arrived])
	})
}

// checkLines wants whole lines, and as many about the download as want says.
func checkLines(trial *rapid.T, out string, want int) {
	whole := out == "" || strings.HasSuffix(out, "\n")
	if !whole || strings.Contains(out, "\r") || strings.Contains(out, "\n\n") ||
		strings.Count(out, "Fetching images: ") != want {
		trial.Fatalf("want %d whole lines about the download, got %q", want, out)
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
