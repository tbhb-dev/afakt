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

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/afaktdistribtest"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/afaktup"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

type slow struct {
	site   *afaktdistribtest.Site
	bundle string
	cut    bool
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
	done  <-chan struct{}
	piece int
}

func (t trickle) Read(data []byte) (int, error) {
	select {
	case <-t.done:
		return 0, io.ErrClosedPipe
	case <-time.After(20 * time.Second):
	}

	count, err := t.from.Read(data[:min(len(data), t.piece)])
	if errors.Is(err, io.EOF) {
		return count, io.EOF
	}

	return count, errors.Join(err)
}

func slowDownloads(t *testing.T, site *afaktdistribtest.Site) {
	t.Helper()
	emptyHome(t, site)

	answers := &slow{site: site, bundle: "", cut: false}
	publish := func() string {
		listed := site.Publish(t, bundle(site.Next()), false)
		answers.bundle = listed.Platforms["linux_amd64"].Digest

		return listed.Version
	}
	deps := afaktup.Deps{
		Process: cli.Process{
			Args: nil, Stdin: nil, Stdout: nil, Stderr: nil, LookupEnv: nil, Version: "",
		},
		Limit:     time.Second,
		List:      site.List,
		Root:      site.Root,
		Transport: answers,
		Verifier:  afaktdistribtest.Verifier{},
	}

	endsAfter(t, deps, "install", 0, 0, publish()+"\n")

	second := publish()

	endsAfter(t, deps, "install", 10*time.Minute, 2, "")

	answers.cut = true

	endsAfter(t, deps, "install", 0, 1, "download: "+site.Host()+": unexpected EOF")

	answers.cut = false

	endsAfter(t, deps, "update", 10*time.Minute, 2, "")
	endsAfter(t, deps, "update", 0, 0, second+"\n")
}

func endsAfter(
	t *testing.T, deps afaktup.Deps, command string, stop time.Duration, code int,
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
		got := prepareCLI(deps, []string{command}, &stdout, &stderr)(ctx)
		took := time.Since(start)
		said := stdout.String() + stderr.String()

		if got != code || !strings.Contains(said, want) || strings.Contains(said, "ten minutes") ||
			stop > 0 && took != stop || stop == 0 && took < 5*time.Minute {
			t.Fatalf("%s: exit %d after %s: %q; want %d, %q", command, got, took, said, code, want)
		}
	})
}
