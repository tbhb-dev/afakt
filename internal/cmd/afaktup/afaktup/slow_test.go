// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup_test

import (
	"bytes"
	"context"
	"errors"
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
		return nil, errors.Join(err)
	}

	outside.Header = request.Header.Clone()
	r.ask <- outside

	response := <-r.answer
	if response == nil {
		return nil, io.ErrClosedPipe
	}

	if strings.HasSuffix(request.URL.Path, "/blobs/"+r.bundle) {
		const pieces = 45

		rest, err := io.ReadAll(response.Body)
		response.Body = &trickle{
			done: request.Context().Done(), rest: rest, cut: r.cut,
			piece: max(len(rest)/pieces, 1), left: len(rest) / 2,
		}

		return response, errors.Join(err)
	}

	return response, nil
}

type trickle struct {
	done        <-chan struct{} // The request's.
	rest        []byte
	piece, left int // left is what still comes before a cut.
	cut         bool
}

func (t *trickle) Read(data []byte) (int, error) {
	select {
	case <-t.done:
		return 0, io.ErrClosedPipe
	case <-time.After(20 * time.Second): // Less than the 30 seconds of silence.
	}

	switch {
	case t.cut && t.left < 0:
		return 0, io.ErrUnexpectedEOF
	case len(t.rest) == 0:
		return 0, io.EOF
	}

	count := copy(data[:min(len(data), t.piece)], t.rest)
	t.rest, t.left = t.rest[count:], t.left-count

	return count, nil
}

func (*trickle) Close() error { return nil }

// slowDownloads checks that a download that keeps receiving data finishes, however
// short the limit of the command is. An interrupt ends it at once, long after that
// limit, and sets no wait. A connection that breaks then is the host's failure, not
// the limit's.
func slowDownloads(t *testing.T, site *releasetest.Site) {
	t.Helper()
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

	ends("install", 0, 0, publish()+"\n")

	second := publish()
	ends("install", 10*time.Minute, 2, "")

	slow.cut = true
	ends("install", 0, 1, "download: "+site.Host()+": unexpected EOF")

	slow.cut = false
	ends("update", 10*time.Minute, 2, "")
	ends("update", 0, 0, second+"\n") // Without a wait for the interrupted one.
}
