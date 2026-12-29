// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

const (
	launchID = "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz"
	source   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	copied   = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// pipe is a listener for the one connection that a download makes.
type pipe struct{ conns chan net.Conn }

func (p pipe) Accept() (net.Conn, error) {
	conn, ok := <-p.conns
	if !ok {
		return nil, net.ErrClosed
	}

	return conn, nil
}

func (pipe) Close() error   { return nil }
func (pipe) Addr() net.Addr { return new(net.UnixAddr) }

// download asks a server with this handler for the launch's repository.
func download(ctx context.Context, t *testing.T, handler http.HandlerFunc) (string, string, error) {
	t.Helper()

	listener := pipe{conns: make(chan net.Conn, 1)}
	client := NewLink(nil)
	client.open = func(context.Context) (net.Conn, error) {
		near, far := net.Pipe()
		listener.conns <- far

		return near, nil
	}

	var server http.Server

	server.Handler, server.Protocols = handler, client.protocols
	go func() { _ = server.Serve(listener) }()

	defer func() {
		close(listener.conns)

		_ = server.Close()
	}()

	info, file, err := client.LaunchRepository(ctx, launchID, source)
	if err != nil || file == nil {
		return "", "", err
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(file)
	if info.Size != int64(len(data)) || info.Source != source || info.Commit != copied {
		t.Errorf("got %+v with %d bytes", info, len(data))
	}

	return string(data), info.Format, err
}

// answer sends an answer that announces a size.
func answer(writer http.ResponseWriter, status int, from, commit, size, body string) {
	writer.Header().Set(sourceHeader, from)
	writer.Header().Set(commitHeader, commit)

	if size != "" {
		writer.Header().Set("Content-Length", size)
	}

	writer.WriteHeader(status)
	_, _ = io.WriteString(writer, body)
	_ = http.NewResponseController(writer).Flush()
}

// Safety: only a whole bundle of the launch's own commit comes back.
func TestLaunchRepository(t *testing.T) {
	t.Parallel()

	const good, body = http.StatusOK, "bundle"

	long := strings.Repeat("c", 64)

	for name, test := range map[string]struct {
		status                   int
		source, copy, size, body string
		want                     string
	}{
		"whole":          {good, source, copied, "6", body, body},
		"short":          {good, source, copied, "7", body, ""},
		"long":           {good, source, copied, "5", body, ""},
		"no size":        {good, source, copied, "", body, ""},
		"empty":          {good, source, copied, "0", "", ""},
		"other source":   {good, copied, copied, "6", body, ""},
		"no source":      {good, "", copied, "6", body, ""},
		"no commit":      {good, source, "", "6", body, ""},
		"not an ID":      {good, source, strings.Repeat("B", 40), "6", body, ""},
		"other format":   {good, source, long, "6", body, ""},
		"unknown launch": {http.StatusNotFound, source, copied, "6", body, ""},
		"failed Git":     {http.StatusInternalServerError, source, copied, "6", body, ""},
		"redirect":       {http.StatusFound, source, copied, "6", body, ""},
	} {
		asked := make(chan string, 2)

		got, format, err := download(
			t.Context(),
			t,
			func(writer http.ResponseWriter, r *http.Request) {
				asked <- r.Method + " " + r.Proto + " " + r.URL.Path

				answer(writer, test.status, test.source, test.copy, test.size, test.body)
			},
		)
		if got != test.want || (err == nil) != (test.want != "") || err == nil && format != "sha1" {
			t.Errorf("%s: got %q in %q: %v", name, got, format, err)
		}

		request := <-asked
		if request != "GET HTTP/2.0 /v1/agent-launches/"+launchID+"/repository" || len(asked) != 0 {
			t.Errorf("%s: asked %q, and %d times more", name, request, len(asked))
		}
	}
}

// Liveness: a download ends 3 minutes after the request without an answer, 30 seconds
// after the last byte, or with ctx. One that goes on isn't cut off.
func TestLaunchRepositoryTime(t *testing.T) {
	t.Parallel()

	const parts, pause = 10, 29 * time.Second

	for name, test := range map[string]struct {
		limit  time.Duration
		answer func(http.ResponseWriter, *http.Request)
		took   time.Duration
		want   error
	}{
		"no answer": {time.Hour, func(_ http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		}, bundleLimit, errQuiet},
		"no body": {time.Hour, func(writer http.ResponseWriter, r *http.Request) {
			answer(writer, http.StatusOK, source, copied, "6", "")
			<-r.Context().Done()
		}, quietLimit, errQuiet},
		"stops": {time.Hour, func(writer http.ResponseWriter, r *http.Request) {
			answer(writer, http.StatusOK, source, copied, "7", "bundle")
			<-r.Context().Done()
		}, quietLimit, errQuiet},
		"over": {time.Second, func(_ http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		}, time.Second, context.DeadlineExceeded},
		"slow": {time.Hour, func(writer http.ResponseWriter, _ *http.Request) {
			answer(writer, http.StatusOK, source, copied, strconv.Itoa(parts), "")

			for range parts {
				time.Sleep(pause)

				_, _ = io.WriteString(writer, "x")
				_ = http.NewResponseController(writer).Flush()
			}
		}, parts * pause, nil},
	} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), test.limit)
			defer cancel()

			started := time.Now()
			got, _, err := download(ctx, t, test.answer)

			if took := time.Since(started); took != test.took || !errors.Is(err, test.want) ||
				test.want == nil && (err != nil || len(got) != parts) {
				t.Errorf("%s: %d bytes and %v after %v, want %v after %v",
					name, len(got), err, took, test.want, test.took)
			}
		})
	}
}
