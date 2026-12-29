// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/supervisorlink"
	"go.tbhb.dev/afakt/internal/domain/agent"
	domain "go.tbhb.dev/afakt/internal/domain/workload"
)

const personsFolder = "/Users/person/plans"

var errGit = errors.New("git failed in " + personsFolder)

// repositories is a fake of the launches' repositories.
type repositories func(ctx context.Context, launchID string) (*bundle, error)

func (r repositories) Bundle(
	ctx context.Context, launchID string,
) (domain.BundleInfo, io.ReadCloser, error) {
	var info domain.BundleInfo

	made, err := r(ctx, launchID)
	if err != nil {
		return info, nil, err
	}

	info.Size, info.Source, info.Commit = made.Size(), "source", "commit"

	return info, made, nil
}

type bundle struct {
	*strings.Reader

	closed atomic.Bool
}

func bundleOf(text string) *bundle {
	made := new(bundle)
	made.Reader = strings.NewReader(text)

	return made
}

func (b *bundle) Close() error {
	b.closed.Store(true)

	return nil
}

// pipes is a listener in memory, so a test of time limits doesn't wait for them.
type pipes chan net.Conn

func (p pipes) Accept() (net.Conn, error) {
	conn, ok := <-p
	if !ok {
		return nil, net.ErrClosed
	}

	return conn, nil
}

func (p pipes) Close() error {
	close(p)

	return nil
}

func (p pipes) Addr() net.Addr { return new(net.UnixAddr) }

// link is a server in memory, and the client of a worker.
type link struct {
	client *http.Transport
	logs   bytes.Buffer
	stop   func() error // Returns what Serve returned.
}

func startLink(t *testing.T, from supervisorlink.Repositories) *link {
	t.Helper()

	server, listener, done := new(link), make(pipes), make(chan error, 1)
	ctx, cancel := context.WithCancel(t.Context())
	log := slog.New(slog.NewTextHandler(&server.logs, nil))

	go func() {
		var opts supervisorlink.Options

		opts.Own, opts.Repositories = anyone, from
		done <- supervisorlink.Serve(ctx, log, listener, opts, gateway(echo))
	}()

	server.client = new(http.Transport)
	server.client.Protocols = new(http.Protocols)
	server.client.Protocols.SetUnencryptedHTTP2(true)
	server.client.DialContext = func(context.Context, string, string) (net.Conn, error) {
		near, far := net.Pipe()
		listener <- far

		return near, nil
	}
	server.stop = func() error {
		cancel()

		defer server.client.CloseIdleConnections()

		return <-done
	}

	return server
}

// ask returns the status and headers of the answer, and its body.
func (l *link) ask(t *testing.T, method string) (string, io.Reader) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), method,
		"http://afakt/v1/agent-launches/launch/repository", nil)
	if err != nil {
		t.Fatal(err)

		return "", nil
	}

	response, err := l.client.RoundTrip(request)
	if err != nil {
		t.Fatal(err)

		return "", nil
	}

	t.Cleanup(func() { _ = response.Body.Close() })

	header := response.Header

	return fmt.Sprint(response.StatusCode, response.ContentLength, header[contentType],
		header["Cache-Control"], header["Afakt-Repository-Source"],
		header["Afakt-Repository-Commit"]), response.Body
}

func TestRepository(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		made, asked := bundleOf("the bundle"), ""
		server := startLink(t, repositories(func(_ context.Context, id string) (*bundle, error) {
			asked += id + " "

			<-time.After(90 * time.Second) // Longer than the server's limit for other answers.

			return made, nil
		}))

		for _, method := range []string{http.MethodHead, http.MethodPost, http.MethodDelete} {
			got, _ := server.ask(t, method)
			if !strings.HasPrefix(got, "405 ") || asked != "" {
				t.Errorf("%s: %s, asked for %q", method, got, asked)
			}
		}

		got, body := server.ask(t, http.MethodGet)
		data, err := io.ReadAll(body)
		stopped := server.stop()

		const want = "200 10 [application/octet-stream] [no-store] [source] [commit]"
		if got != want || string(data) != "the bundle" || asked != "launch " ||
			!made.closed.Load() || err != nil || stopped != nil {
			t.Errorf("got %s, %q for %q, closed: %t, %v, %v\nwant %s",
				got, data, asked, made.closed.Load(), err, stopped, want)
		}
	})
}

func TestNoRepository(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		from   supervisorlink.Repositories
		status string
		logged string
		after  time.Duration
	}{
		"no repositories": {nil, "404 ", "", 0},
		"no launch": {repositories(func(context.Context, string) (*bundle, error) {
			return nil, agent.ErrNoRepository
		}), "404 ", "", 0},
		"Git fails": {repositories(func(context.Context, string) (*bundle, error) {
			return nil, errGit
		}), "500 ", "launch=launch timeout=false", 0},
		"Git hangs": {repositories(func(ctx context.Context, _ string) (*bundle, error) {
			<-ctx.Done()

			return nil, errors.Join(errGit, ctx.Err())
		}), "500 ", "launch=launch timeout=true", 2 * time.Minute},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				server, asked := startLink(t, test.from), time.Now()
				got, body := server.ask(t, http.MethodGet)
				took := time.Since(asked)
				data, _ := io.ReadAll(body)
				err := server.stop()
				_, warning, _ := strings.Cut(server.logs.String(), "level=WARN")

				if err != nil || !strings.HasPrefix(got, test.status) || took != test.after ||
					(warning == "") != (test.logged == "") || !strings.Contains(warning, test.logged) ||
					strings.Contains(string(data)+warning, personsFolder) {
					t.Errorf("%s after %s, %q, %v, log %s", got, took, data, err, warning)
				}
			})
		})
	}
}

// A worker that reads slowly gets everything. One that stops reading, or a server that
// stops, ends the answer, and the worker sees that a part is missing.
func TestRepositoryProgress(t *testing.T) {
	t.Parallel()

	const (
		size  = 20 << 20 // Far more than what HTTP/2 sends ahead.
		never = 1000 * time.Hour
	)

	for name, test := range map[string]struct {
		pause time.Duration // Before each MiB.
		stop  time.Duration // When the server stops.
		whole bool
	}{
		"slow":         {20 * time.Second, never, true},
		"stuck":        {time.Hour, never, false},
		"server's end": {time.Hour, time.Second, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				made := bundleOf(strings.Repeat("a", size))
				server := startLink(t, repositories(
					func(context.Context, string) (*bundle, error) { return made, nil },
				))
				_, body := server.ask(t, http.MethodGet)
				stopped := make(chan error, 1)

				// An answer that goes on makes it an error.
				time.AfterFunc(test.stop, func() { stopped <- server.stop() })

				var (
					count, part int64
					err         error
				)

				for err == nil {
					time.Sleep(test.pause)

					part, err = io.CopyN(io.Discard, body, 1<<20)
					count += part
				}

				end := <-stopped
				if whole := errors.Is(err, io.EOF); whole != test.whole ||
					whole != (count == size) || !made.closed.Load() || end != nil {
					t.Errorf("%d bytes, %v, closed: %t, %v", count, err, made.closed.Load(), end)
				}
			})
		})
	}
}
