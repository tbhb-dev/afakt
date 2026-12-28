// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releasetest"
	source "go.tbhb.dev/afakt/internal/bootstrap/afaktup"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/afaktup"
)

// relay sends each request from outside the bubble of synctest, so that no
// connection belongs to it. A bundle then arrives in pieces over 15 minutes.
type relay struct {
	ask    chan *http.Request // Both are from outside every bubble.
	answer chan *http.Response
	bundle string // The digest of the bundle that arrives slowly.
	cut    bool   // The connection breaks halfway.
}

func (r *relay) serve(next http.RoundTripper) {
	for request := range r.ask {
		response, err := next.RoundTrip(request)
		if err == nil {
			var data []byte

			data, err = io.ReadAll(response.Body)
			_ = response.Body.Close()
			response.Body = io.NopCloser(bytes.NewReader(data))
		}

		if err != nil {
			response = nil
		}

		r.answer <- response
	}
}

func (r *relay) RoundTrip(request *http.Request) (*http.Response, error) {
	outside, err := http.NewRequestWithContext(
		context.Background(), request.Method, request.URL.String(), nil)
	if err != nil {
		return nil, err //nolint:wrapcheck // As a transport does.
	}

	outside.Header = request.Header.Clone()
	r.ask <- outside

	response := <-r.answer
	if response == nil {
		return nil, io.ErrClosedPipe
	}

	if strings.HasSuffix(request.URL.Path, "/blobs/"+r.bundle) {
		const pieces = 45

		response.Body = &trickle{
			ctx: request.Context(), data: response.Body,
			piece: max(int(response.ContentLength)/pieces, 1), cut: r.cut, sent: 0,
			size: int(response.ContentLength),
		}
	}

	return response, nil
}

type trickle struct {
	ctx               context.Context //nolint:containedctx // It lives as long as the body.
	data              io.ReadCloser
	piece, sent, size int
	cut               bool
}

func (t *trickle) Read(data []byte) (int, error) {
	select {
	case <-t.ctx.Done():
		return 0, t.ctx.Err() //nolint:wrapcheck // As a body does.
	case <-time.After(20 * time.Second): // Less than the 30 seconds of silence.
	}

	if t.cut && t.sent > t.size/2 {
		return 0, io.ErrUnexpectedEOF
	}

	count, err := t.data.Read(data[:min(len(data), t.piece)])
	t.sent += count

	return count, err //nolint:wrapcheck // The end stays the end.
}

func (t *trickle) Close() error { return t.data.Close() } //nolint:wrapcheck // As a body does.

// A download that keeps receiving data finishes, however short the limit of the
// command is. An interrupt ends it at once, long after that limit, and sets no
// wait. A connection that breaks then is the host's failure, not the limit's.
//
//nolint:paralleltest // It sets HOME.
func TestSlowDownload(t *testing.T) {
	site := releasetest.New(t)
	emptyHome(t, site)

	slow := &relay{
		ask: make(chan *http.Request), answer: make(chan *http.Response), bundle: "", cut: false,
	}
	publish := func() string {
		listed := site.Publish(t, bundle(site.Next()), false)
		slow.bundle = listed.Platforms["linux_amd64"].Digest

		return listed.Version
	}

	go slow.serve(site.Transport())
	t.Cleanup(func() { close(slow.ask) })

	options := afaktup.Options{
		Version: "v1.2.3", Limit: time.Second,
		Source: source.Source{
			List: site.List, Root: site.Root, Transport: slow, Verifier: releasetest.Verifier{},
		},
	}
	// ends runs a command, which an interrupt stops after stop, if that isn't zero.
	ends := func(command string, stop time.Duration, code int, want string) {
		t.Helper()

		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			if stop > 0 {
				time.AfterFunc(stop, cancel)
			}

			var stdout, stderr strings.Builder

			start := time.Now()
			got := afaktup.Main(ctx, options, []string{command}, &stdout, &stderr)
			took := time.Since(start)
			said := stdout.String() + stderr.String()

			if got != code || !strings.Contains(said, want) || strings.Contains(said, "ten minutes") ||
				stop > 0 && took != stop || stop == 0 && took < 5*time.Minute {
				t.Fatalf("%s: exit %d after %s: %q; want %d, %q", command, got, took, said, code, want)
			}
		})
	}

	first := publish()
	ends("install", 10*time.Minute, 2, "")

	slow.cut = true
	ends("install", 0, 1, "download: "+site.Host()+": unexpected EOF")

	slow.cut = false
	ends("install", 0, 0, first+"\n")

	second := publish()
	ends("update", 10*time.Minute, 2, "")
	ends("update", 0, 0, second+"\n") // Without a wait for the interrupted one.
}
