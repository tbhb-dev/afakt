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
	"testing/iotest"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releasetest"
	source "go.tbhb.dev/afakt/internal/bootstrap/afaktup"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/afaktup"
)

// slow answers as site does, on the clock of synctest. A bundle arrives in pieces
// over 15 minutes.
type slow struct {
	site   *releasetest.Site
	bundle string // The digest of the bundle that arrives slowly.
	cut    bool   // The connection breaks halfway.
}

func (s *slow) RoundTrip(request *http.Request) (*http.Response, error) {
	response := s.site.Answer(request)
	if !strings.HasSuffix(request.URL.Path, "/blobs/"+s.bundle) {
		return response, nil
	}

	const pieces = 45

	data, err := io.ReadAll(response.Body)

	rest := io.Reader(bytes.NewReader(data))
	if s.cut {
		rest = io.MultiReader(io.LimitReader(rest, int64(len(data)/2)),
			iotest.ErrReader(io.ErrUnexpectedEOF))
	}

	response.Body = io.NopCloser(
		trickle{rest, request.Context().Done(), max(len(data)/pieces, 1)},
	)

	return response, errors.Join(err)
}

type trickle struct {
	from  io.Reader
	done  <-chan struct{} // The request's.
	piece int
}

func (t trickle) Read(data []byte) (int, error) {
	select {
	case <-t.done:
		return 0, io.ErrClosedPipe
	case <-time.After(20 * time.Second): // Less than the 30 seconds of silence.
	}

	count, err := t.from.Read(data[:min(len(data), t.piece)])
	if errors.Is(err, io.EOF) {
		return count, io.EOF
	}

	return count, errors.Join(err)
}

// slowDownloads checks that a download that keeps receiving data finishes, however
// short the limit of the command is. An interrupt ends it at once, long after that
// limit, and sets no wait. A connection that breaks then is the host's failure, not
// the limit's.
func slowDownloads(t *testing.T, site *releasetest.Site) {
	t.Helper()
	emptyHome(t, site)

	answers := &slow{site: site, bundle: "", cut: false}
	publish := func() string {
		listed := site.Publish(t, bundle(site.Next()), false)
		answers.bundle = listed.Platforms["linux_amd64"].Digest

		return listed.Version
	}
	options := afaktup.Options{
		Version: "", Limit: time.Second,
		Source: source.Source{
			List: site.List, Root: site.Root, Transport: answers, Verifier: releasetest.Verifier{},
		},
	}

	endsAfter(t, options, "install", 0, 0, publish()+"\n")

	second := publish()

	endsAfter(t, options, "install", 10*time.Minute, 2, "")

	answers.cut = true

	endsAfter(t, options, "install", 0, 1, "download: "+site.Host()+": unexpected EOF")

	answers.cut = false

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
