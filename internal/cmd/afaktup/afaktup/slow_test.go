// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup_test

import (
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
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
	ask    chan question // Both channels are from outside every bubble.
	answer chan *httptest.ResponseRecorder
	bundle string // The digest of the bundle that arrives slowly.
	cut    bool   // The connection breaks halfway.
}

// question is what crosses over of a request. The rest belongs to the bubble.
type question struct {
	method, address string
	header          http.Header
}

// newRelay answers with next until the test ends.
func newRelay(t *testing.T, next http.RoundTripper) *relay {
	t.Helper()

	slow := new(relay)
	slow.ask, slow.answer = make(chan question), make(chan *httptest.ResponseRecorder)

	go slow.serve(t.Context(), next)

	t.Cleanup(func() { close(slow.ask) })

	return slow
}

func (r *relay) RoundTrip(request *http.Request) (*http.Response, error) {
	r.ask <- question{request.Method, request.URL.String(), request.Header.Clone()}

	recorded := <-r.answer
	if recorded == nil {
		return nil, io.ErrClosedPipe
	}

	response := recorded.Result()

	if !strings.HasSuffix(request.URL.Path, "/blobs/"+r.bundle) {
		return response, nil
	}

	const pieces = 45

	rest, err := io.ReadAll(response.Body)
	response.Body = &trickle{
		done: request.Context().Done(), rest: rest, cut: r.cut,
		piece: max(len(rest)/pieces, 1), left: len(rest) / 2,
	}

	return response, errors.Join(err)
}

func (r *relay) serve(ctx context.Context, next http.RoundTripper) {
	for asked := range r.ask {
		r.answer <- record(ctx, next, asked)
	}
}

// record reads the whole answer to asked, or returns nothing.
func record(
	ctx context.Context,
	next http.RoundTripper,
	asked question,
) *httptest.ResponseRecorder {
	request, err := http.NewRequestWithContext(ctx, asked.method, asked.address, nil)
	if err != nil {
		return nil
	}

	request.Header = asked.header

	response, err := next.RoundTrip(request)
	if err != nil || response == nil {
		return nil
	}

	recorded := httptest.NewRecorder()
	maps.Copy(recorded.Header(), response.Header)
	recorded.WriteHeader(response.StatusCode)

	_, err = io.Copy(recorded, response.Body)
	if errors.Join(err, response.Body.Close()) != nil {
		return nil
	}

	return recorded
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

	slow := newRelay(t, site.Transport())
	publish := func() string {
		listed := site.Publish(t, bundle(site.Next()), false)
		slow.bundle = listed.Platforms["linux_amd64"].Digest

		return listed.Version
	}
	options := afaktup.Options{
		Version: "", Limit: time.Second,
		Source: source.Source{
			List: site.List, Root: site.Root, Transport: slow, Verifier: releasetest.Verifier{},
		},
	}

	endsAfter(t, options, "install", 0, 0, publish()+"\n")

	second := publish()

	endsAfter(t, options, "install", 10*time.Minute, 2, "")

	slow.cut = true

	endsAfter(t, options, "install", 0, 1, "download: "+site.Host()+": unexpected EOF")

	slow.cut = false

	endsAfter(t, options, "update", 10*time.Minute, 2, "")
	endsAfter(t, options, "update", 0, 0, second+"\n") // Without a wait for the interrupted one.
}

// endsAfter runs a command on the clock of synctest, which an interrupt stops after
// stop, if that isn't zero. Without one, the command has to take longer than its
// limit. No output may blame the limit.
func endsAfter(
	t *testing.T, options afaktup.Options, command string, stop time.Duration, code int,
	want string,
) {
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
