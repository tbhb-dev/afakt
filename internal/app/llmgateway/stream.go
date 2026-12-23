// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	// requestTimeout is how long the caller has to send its whole request.
	requestTimeout = 5 * time.Minute
	// writeTimeout is how long the caller has to take each piece of an answer.
	writeTimeout     = 5 * time.Minute
	gatewayError     = "Afakt-Gateway-Error"
	upstreamRedirect = "upstream-redirect"
	upstreamFailed   = "upstream-unreachable"
	credentialEcho   = "credential-echo" //nolint:gosec // A code, not a credential.
)

// Forwarder sends a harness's model requests to the provider and streams the
// answers back.
type Forwarder struct {
	provider port.ModelProvider
	log      *slog.Logger
}

// NewForwarder returns a forwarder. The logger's attributes say whose requests
// these are.
func NewForwarder(provider port.ModelProvider, log *slog.Logger) *Forwarder {
	return &Forwarder{provider: provider, log: log}
}

// Forward reads the harness's request from message, sends it with token in place
// of the harness's credential, and answers writer.
//
// ctx is the context of the caller's request, or a child of it. When it ends,
// every blocked call ends too. Forward then panics with [http.ErrAbortHandler],
// as it does whenever an answer can't be completed, so it has to run in the
// handler's own goroutine.
func (f *Forwarder) Forward(
	ctx context.Context, writer http.ResponseWriter, message io.Reader, token string,
) {
	out := &callerWriter{ //nolint:exhaustruct_v5 // Nothing is over or closed yet.
		ResponseWriter: writer, control: http.NewResponseController(writer),
	}

	stop := context.AfterFunc(ctx, out.cut)

	defer func() {
		stop()
		out.close()
	}()

	f.forward(ctx, out, message, token)
	// The last bytes leave while the caller's time limit still holds.
	abortOn(out.FlushError())
	abortOn(ctx.Err())
}

func (f *Forwarder) forward(
	ctx context.Context, out *callerWriter, message io.Reader, token string,
) {
	out.limit(out.control.SetReadDeadline, requestTimeout)

	request, err := Rebuild(message, token)

	abortOn(ctx.Err())

	if err != nil {
		refused(err).Write(out)

		return
	}

	// An HTTP/1.1 server would take a later timeout for the caller leaving.
	out.limit(out.control.SetReadDeadline, 0)

	response, err := f.provider.Send(ctx, request)

	abortOn(ctx.Err())

	if err != nil {
		// The error's text can quote the provider's bytes, so it goes nowhere.
		unreachable(err).Write(out)

		return
	}

	defer func() { _ = response.Body.Close() }()

	header := http.Header(response.Header)
	for name := range header {
		// Only the gateway says what the gateway did.
		if strings.HasPrefix(strings.ToLower(name), "afakt-") {
			delete(header, name)
		}
	}

	//nolint:exhaustruct_v5 // Relay reads these alone.
	NewEchoCheck(f.log, token).Relay(ctx, out, &http.Response{
		StatusCode: response.Status, Header: header, Body: response.Body,
	})
}

// refused is the refusal that answers a request that Rebuild didn't accept.
func refused(err error) *RefusalError {
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return refusal(http.StatusRequestTimeout, "request-timeout",
			"the request took too long to arrive", nil)
	}

	if answer, ok := errors.AsType[*RefusalError](err); ok {
		return answer
	}

	return refusal(http.StatusBadRequest, "invalid-request", "the request can't be read", nil)
}

func unreachable(err error) *RefusalError {
	if errors.Is(err, port.ErrModelRedirect) {
		return refusal(http.StatusBadGateway, upstreamRedirect,
			"the model provider redirected the request", nil)
	}

	return refusal(http.StatusBadGateway, upstreamFailed,
		"the model provider gave no answer", nil)
}

// callerWriter limits how long the caller can keep a write waiting.
//
// A deadline that's set after the handler returned crashes the server, so every
// deadline is set under the lock that close takes.
type callerWriter struct {
	http.ResponseWriter

	control *http.ResponseController

	mu           sync.Mutex
	over, closed bool
}

func (w *callerWriter) Write(data []byte) (int, error) {
	w.limit(w.control.SetWriteDeadline, writeTimeout)
	defer w.limit(w.control.SetWriteDeadline, 0)

	return w.ResponseWriter.Write(data) //nolint:wrapcheck // A writer's errors pass unchanged.
}

// FlushError is what [http.ResponseController] calls to flush.
func (w *callerWriter) FlushError() error {
	w.limit(w.control.SetWriteDeadline, writeTimeout)
	defer w.limit(w.control.SetWriteDeadline, 0)

	return w.control.Flush() //nolint:wrapcheck // A writer's errors pass unchanged.
}

// limit sets one of the caller's deadlines to the duration from now, or removes
// it if the duration is zero.
func (w *callerWriter) limit(set func(time.Time) error, after time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.over || w.closed {
		return
	}

	var deadline time.Time
	if after > 0 {
		deadline = time.Now().Add(after)
	}

	// A writer without deadlines, as in a test, has nothing to limit.
	_ = set(deadline)
}

// cut ends every blocked read and write of the caller.
func (w *callerWriter) cut() {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.over = true

	if !w.closed {
		now := time.Now()
		_ = w.control.SetWriteDeadline(now)
		_ = w.control.SetReadDeadline(now)
	}
}

func (w *callerWriter) close() {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.closed = true
}
