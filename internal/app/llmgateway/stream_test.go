// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway_test

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/port"
)

var errStatusLine = errors.New("malformed status line")

type provider func(context.Context, port.ModelRequest) (port.ModelResponse, error)

func (p provider) Send(
	ctx context.Context, _ port.ModelScope, r port.ModelRequest,
) (port.ModelResponse, error) {
	return p(ctx, r)
}

func answers(header http.Header, body io.Reader) provider {
	return func(context.Context, port.ModelRequest) (port.ModelResponse, error) {
		return port.ModelResponse{
			Status: http.StatusOK, Header: header, Body: io.NopCloser(body),
		}, nil
	}
}

// full is a provider that answers each request.
func full(ctx context.Context, sent port.ModelRequest) (port.ModelResponse, error) {
	return answers(http.Header{}, strings.NewReader("answer"))(ctx, sent)
}

func binding() llmgateway.Binding {
	return llmgateway.Binding{
		Scope:   port.ModelScope{WorkloadID: "workload", SecretID: "secret", SecretVersion: 1},
		Profile: llmprofile.Ref{Provider: llmprofile.ClaudeCode, Name: "test"},
	}
}

func harness() string {
	return post(credential+beta+"Content-Length: 17\r\n", `{"model":"haiku"}`)
}

// received is what the harness got.
type received struct {
	status int
	header http.Header
	body   string
	err    error
	log    string
}

// serve sends one request through a real server.
func serve(t *testing.T, upstream provider, http2 bool, message string) received {
	t.Helper()

	var log bytes.Buffer

	forwarder := llmgateway.NewForwarder(upstream, slog.New(slog.NewTextHandler(&log, nil)))
	done := make(chan struct{})
	handle := func(writer http.ResponseWriter, r *http.Request) {
		defer close(done)

		forwarder.Forward(r.Context(), writer, r.Body, token, binding())
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(handle))
	server.EnableHTTP2 = http2
	server.StartTLS()
	t.Cleanup(server.Close)

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, server.URL, strings.NewReader(message),
	)
	if err != nil {
		t.Fatal(err)
	}

	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}

	if response == nil {
		t.Fatal("no answer")

		return received{} //nolint:exhaustruct_v5 // Never reached.
	}

	body, readErr := io.ReadAll(response.Body)
	_ = response.Body.Close()

	<-done

	logged := log.String()
	if strings.Count(logged, "\n") != 1 || strings.Contains(logged, token) ||
		strings.Contains(logged, errStatusLine.Error()) ||
		!strings.Contains(logged, "workload_id=workload profile=claude-code:test "+
			"secret_id=secret secret_version=1 ") {
		t.Fatalf("unexpected request log %q", logged)
	}

	return received{response.StatusCode, response.Header, string(body), readErr, logged}
}

func TestForwardAnswers(t *testing.T) {
	t.Parallel()

	upstream := provider(func(
		ctx context.Context, sent port.ModelRequest,
	) (port.ModelResponse, error) {
		if sent.Header[0].Value != "Bearer "+token || string(sent.Body) != `{"model":"haiku"}` {
			t.Errorf("sent %+v", sent)
		}

		header := http.Header{
			"Retry-After": {"3"}, "Afakt-Llm-Gateway-Error": {"forged"},
		}

		return answers(header, strings.NewReader("answer"))(ctx, sent)
	})

	got := serve(t, upstream, true, harness())
	if got.err != nil || got.body != "answer" || got.header.Get("Afakt-Llm-Gateway-Error") != "" {
		t.Fatalf("body %q, header %v, error %v", got.body, got.header, got.err)
	}

	if !strings.Contains(got.log, "outcome=ok") ||
		!strings.Contains(got.log, "request_bytes=17 response_bytes=6") {
		t.Errorf("log %q", got.log)
	}

	if got.header.Get("Retry-After") != "3" {
		t.Errorf("header %v", got.header)
	}
}

func TestForwardRefuses(t *testing.T) {
	t.Parallel()

	const unreachable = "upstream-unreachable"

	fails := func(err error) provider {
		return func(context.Context, port.ModelRequest) (port.ModelResponse, error) {
			return port.ModelResponse{}, err
		}
	}
	wrapping := func(err error) provider { return fails(fmt.Errorf("%w: %w", errStatusLine, err)) }
	quoting := fmt.Errorf("%w: %s: %w", errStatusLine, token, os.ErrDeadlineExceeded)

	for name, test := range map[string]struct {
		upstream      provider
		message, code string
		status        int
		cause         string
	}{
		"no answer": {fails(quoting), harness(), unreachable, 502, "i/o timeout"},
		"redirect": {
			wrapping(port.ErrModelRedirect), harness(), "upstream-redirect", 502,
			"model provider redirected the request",
		},
		"certificate": {
			wrapping(port.ErrModelCertificate), harness(), unreachable, 502,
			"model provider's certificate isn't accepted",
		},
		"address": {
			wrapping(&port.ModelAddressError{Name: "provider.test", Kind: "private address"}),
			harness(), unreachable, 502,
			"refused the address of provider.test: private address",
		},
		"echo": {
			answers(http.Header{"X-Echo": {token}}, strings.NewReader("")),
			harness(), echoed, 502, "",
		},
		"request": {fails(quoting), "nonsense", "invalid-request", 400, ""},
	} {
		got := serve(t, test.upstream, false, test.message)
		if got.err != nil || got.status != test.status ||
			got.header.Get("Afakt-Llm-Gateway-Error") != test.code ||
			!strings.Contains(got.log, "reason="+test.code) ||
			strings.Contains(got.log, " error=") != (test.cause != "") ||
			!strings.Contains(got.log, test.cause) ||
			!strings.HasPrefix(got.body, `{"type":"error",`) || strings.Contains(got.body, token) {
			t.Errorf("%s: status %d, body %q, error %v", name, got.status, got.body, got.err)
		}
	}
}

// An answer that breaks off never looks complete to the harness.
func TestForwardCuts(t *testing.T) {
	t.Parallel()

	for _, http2 := range []bool{false, true} {
		for name, body := range map[string]*chunks{
			"cut-upstream": {left: []string{"data: 1"}, end: io.ErrUnexpectedEOF},
			echoed:         {left: []string{"data: 1", token}, end: io.EOF},
		} {
			got := serve(t, answers(http.Header{}, body), http2, harness())
			if got.err == nil || strings.Contains(got.body, token) ||
				!strings.Contains(got.log, "outcome="+name) {
				t.Errorf("%s, HTTP/2 %v: body %q, error %v", name, http2, got.body, got.err)
			}
		}
	}
}

// caller is a harness's side whose reads and writes end only at a deadline.
type caller struct {
	*httptest.ResponseRecorder

	request     *io.PipeReader
	read, write *time.Timer
	expired     chan struct{}
}

// arm replaces the timer of a deadline, which fires then unless it's zero.
func arm(timer **time.Timer, deadline time.Time, fire func()) error {
	if *timer != nil {
		(*timer).Stop()
	}

	if !deadline.IsZero() {
		*timer = time.AfterFunc(time.Until(deadline), fire)
	}

	return nil
}

func (c *caller) SetReadDeadline(deadline time.Time) error {
	return arm(&c.read, deadline, func() { _ = c.request.CloseWithError(os.ErrDeadlineExceeded) })
}

func (c *caller) SetWriteDeadline(deadline time.Time) error {
	return arm(&c.write, deadline, func() { close(c.expired) })
}

// Write never gets anywhere, as with a harness that has stopped reading.
func (c *caller) Write([]byte) (int, error) {
	<-c.expired

	return 0, os.ErrDeadlineExceeded
}

// held is an upstream body that only the end of its context stops.
type held struct{ ctx context.Context } //nolint:containedctx // The connection's.

func (h held) Read([]byte) (int, error) {
	<-h.ctx.Done()

	return 0, io.ErrClosedPipe
}

type blocked struct {
	upstream provider
	sends    bool
	limit    time.Duration
}

func blockedStates() map[string]blocked {
	waits := provider(func(ctx context.Context, _ port.ModelRequest) (port.ModelResponse, error) {
		<-ctx.Done()

		return port.ModelResponse{}, ctx.Err()
	})
	silent := provider(func(ctx context.Context, _ port.ModelRequest) (port.ModelResponse, error) {
		body := io.NopCloser(held{ctx})

		return port.ModelResponse{Status: http.StatusOK, Header: nil, Body: body}, nil
	})

	return map[string]blocked{
		// The client has its own limits on the provider.
		"request": {full, false, 5 * time.Minute},
		"sending": {waits, true, 0},
		"answer":  {silent, true, 0},
		"caller":  {full, true, 5 * time.Minute},
	}
}

// forwardBlocked runs one request against a blocked state, and returns how long
// it took and whether the answer was cut.
func forwardBlocked(t *testing.T, state blocked, cancelAfter time.Duration) (time.Duration, bool) {
	t.Helper()

	request, send := io.Pipe()
	defer func() { _ = send.Close() }()

	if state.sends {
		go func() {
			_, _ = io.WriteString(send, harness())
			_ = send.Close()
		}()
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	if cancelAfter > 0 {
		time.AfterFunc(cancelAfter, cancel)
	}

	forwarder := llmgateway.NewForwarder(state.upstream, slog.New(slog.DiscardHandler))
	writer := &caller{ //nolint:exhaustruct_v5 // No timer has started.
		ResponseRecorder: httptest.NewRecorder(), request: request, expired: make(chan struct{}),
	}
	start, cut := time.Now(), false

	func() {
		defer func() { cut = recover() != nil }()

		forwarder.Forward(ctx, writer, request, token, binding())
	}()

	return time.Since(start), cut
}

// A blocked request ends within a second of its cancel, or of its time limit.
func TestForwardUnblocks(t *testing.T) {
	t.Parallel()

	for name, state := range blockedStates() {
		for _, cancelAfter := range []time.Duration{time.Minute, 0} {
			want := cmp.Or(cancelAfter, state.limit)
			if want == 0 {
				continue
			}

			latest := want + time.Second
			if cancelAfter == 0 {
				// The answer to a slow request has the same time to leave.
				latest += state.limit
			}

			synctest.Test(t, func(t *testing.T) {
				took, cut := forwardBlocked(t, state, cancelAfter)
				if (cancelAfter > 0 && !cut) || took < want || took > latest {
					t.Errorf("%s: cut %v after %v", name, cut, took)
				}
			})
		}
	}
}
