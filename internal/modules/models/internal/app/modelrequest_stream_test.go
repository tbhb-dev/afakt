// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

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
	"testing/iotest"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	llm "go.tbhb.dev/afakt/internal/modules/models"
	llmgateway "go.tbhb.dev/afakt/internal/modules/models/internal/app"
)

const token = "sk-ant-oat01-made-up-for-this-test-only" //nolint:gosec // Made up.

var errStatusLine = errors.New("malformed status line")

func ignoreTimeout(context.Context) {}

type provider func(context.Context, llm.ModelRequest) (llm.ModelResponse, io.ReadCloser, error)

func (p provider) Send(
	ctx context.Context, _ llm.ModelScope, r llm.ModelRequest,
) (llm.ModelResponse, io.ReadCloser, error) {
	return p(ctx, r)
}

// scoped is a provider that also sees the scope of each request.
type scoped func(context.Context, llm.ModelScope, llm.ModelRequest) (llm.ModelResponse, io.ReadCloser, error)

func (p scoped) Send(
	ctx context.Context, scope llm.ModelScope, r llm.ModelRequest,
) (llm.ModelResponse, io.ReadCloser, error) {
	return p(ctx, scope, r)
}

func answers(header http.Header, body io.Reader) provider {
	return func(context.Context, llm.ModelRequest) (llm.ModelResponse, io.ReadCloser, error) {
		return llm.ModelResponse{Status: http.StatusOK, Header: header}, io.NopCloser(body), nil
	}
}

// full is a provider that answers each request.
func full(ctx context.Context, sent llm.ModelRequest) (llm.ModelResponse, io.ReadCloser, error) {
	return answers(http.Header{}, strings.NewReader("answer"))(ctx, sent)
}

func binding() llmgateway.Binding {
	return llmgateway.Binding{
		Scope: llm.ModelScope{
			WorkloadID: "workload", SecretID: "secret", SecretVersion: 1, Host: "",
		},
		Profile: llmprofile.Ref{Provider: llmprofile.ClaudeCode, Name: profileName},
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

	var logs bytes.Buffer

	log := slog.New(slog.NewTextHandler(&logs, nil))
	forwarder := llmgateway.NewForwarder(upstream, log, ignoreTimeout)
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

	logged := logs.String()
	if strings.Count(logged, "\n") != 1 || strings.Contains(logged, token) ||
		strings.Contains(logged, errStatusLine.Error()) ||
		!strings.Contains(logged, "workload_id=workload profile=claude-code:test "+
			"secret_id=secret secret_version=1 ") {
		t.Fatalf("unexpected request log %q", logged)
	}

	return received{response.StatusCode, response.Header, string(body), readErr, logged}
}

// The provider gets a long path whole, but the log only its first 300 characters.
func TestForwardAnswers(t *testing.T) {
	t.Parallel()

	logged := "/v1/" + strings.Repeat("x", 296)
	target := logged + "/more?beta=true"

	upstream := provider(func(
		ctx context.Context, sent llm.ModelRequest,
	) (llm.ModelResponse, io.ReadCloser, error) {
		if sent.Target != target || sent.Header[1].Value != "Bearer "+token ||
			string(sent.Body) != `{"model":"haiku"}` {
			t.Errorf("sent %+v", sent)
		}

		return answers(http.Header{"Retry-After": {"3"}}, strings.NewReader("answer"))(ctx, sent)
	})

	got := serve(t, upstream, true, strings.Replace(harness(), messages, target, 1))
	if got.err != nil || got.body != "answer" {
		t.Fatalf("body %q, header %v, error %v", got.body, got.header, got.err)
	}

	if !strings.Contains(got.log, " route="+logged+" status=200 reason=\"\" outcome=ok ") ||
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
		return func(context.Context, llm.ModelRequest) (llm.ModelResponse, io.ReadCloser, error) {
			return llm.ModelResponse{}, nil, err
		}
	}
	wrapping := func(err error) provider { return fails(fmt.Errorf("%w: %w", errStatusLine, err)) }
	quoting := fmt.Errorf("%w: %s: %w", errStatusLine, token, os.ErrDeadlineExceeded)

	for name, test := range map[string]struct {
		upstream      provider
		message, code string
		status        int
		cause, told   string // In the log, and in the answer.
	}{
		"no answer": {fails(quoting), harness(), unreachable, 502, "i/o timeout", ""},
		"certificate": {
			wrapping(llm.ErrModelCertificate), harness(), unreachable, 502,
			"model provider's certificate isn't accepted", "",
		},
		"address": {
			wrapping(&llm.ModelAddressError{Name: "provider.test", Kind: "private address"}),
			harness(), unreachable, 502,
			"refused the address of provider.test: private address",
			"upstream-unreachable: afakt refused the model provider's address",
		},
		"request": {fails(quoting), "nonsense", "invalid-request", 400, "", ""},
	} {
		got := serve(t, test.upstream, false, test.message)
		if got.err != nil || got.status != test.status ||
			got.header.Get("Afakt-Llm-Gateway-Error") != test.code ||
			!strings.Contains(got.log, "reason="+test.code) ||
			strings.Contains(got.log, " error=") != (test.cause != "") ||
			!strings.Contains(got.log, test.cause) || !refusalSays(got.body, test.told) ||
			strings.Contains(got.body, token) {
			t.Errorf("%s: status %d, body %q, error %v", name, got.status, got.body, got.err)
		}
	}
}

// refusalSays says whether body is a refusal in the form that a harness reads, with told in it.
func refusalSays(body, told string) bool {
	return strings.HasPrefix(body, `{"type":"error",`) && strings.Contains(body, told)
}

// An answer that breaks off never looks complete to the harness.
func TestForwardCuts(t *testing.T) {
	t.Parallel()

	for _, http2 := range []bool{false, true} {
		body := io.MultiReader(strings.NewReader("data: 1"), iotest.ErrReader(io.ErrUnexpectedEOF))

		got := serve(t, answers(http.Header{}, body), http2, harness())
		if got.err == nil || got.body != "data: 1" ||
			!strings.Contains(got.log, "outcome=cut-upstream") {
			t.Errorf("HTTP/2 %v: body %q, error %v, log %q", http2, got.body, got.err, got.log)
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
	waits := provider(
		func(ctx context.Context, _ llm.ModelRequest) (llm.ModelResponse, io.ReadCloser, error) {
			<-ctx.Done()

			return llm.ModelResponse{}, nil, ctx.Err()
		},
	)
	silent := provider(
		func(ctx context.Context, _ llm.ModelRequest) (llm.ModelResponse, io.ReadCloser, error) {
			body := io.NopCloser(held{ctx})

			return llm.ModelResponse{Status: http.StatusOK, Header: nil}, body, nil
		},
	)

	return map[string]blocked{
		"request": {full, false, 5 * time.Minute},
		"sending": {waits, true, 4*time.Minute + 45*time.Second},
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

	log := slog.New(slog.DiscardHandler)
	forwarder := llmgateway.NewForwarder(state.upstream, log, ignoreTimeout)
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
				latest += 5 * time.Minute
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

type lateBody struct {
	io.Reader

	closed bool
}

func (b *lateBody) Close() error {
	b.closed = true

	return nil
}

func TestLateHeadCloses(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		body := &lateBody{strings.NewReader("late"), false}
		waitForTimeout := func(ctx context.Context, _ llm.ModelRequest) (llm.ModelResponse, io.ReadCloser, error) {
			<-ctx.Done()

			return llm.ModelResponse{Status: http.StatusOK, Header: nil}, body, nil
		}
		calls, answer := 0, httptest.NewRecorder()
		log := slog.New(slog.DiscardHandler)
		report := func(context.Context) { calls++ }
		gateway := llmgateway.NewForwarder(provider(waitForTimeout), log, report)
		gateway.Forward(t.Context(), answer, strings.NewReader(harness()), token, binding())

		if !body.closed || calls != 1 || answer.Code != http.StatusGatewayTimeout {
			t.Errorf("body closed %v, reports %d, status %d", body.closed, calls, answer.Code)
		}
	})
}
