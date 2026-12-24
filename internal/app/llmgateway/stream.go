// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway

import (
	"cmp"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/support/httphead"
)

const (
	// requestTimeout is how long the caller has to send its whole request.
	requestTimeout = 5 * time.Minute
	// writeTimeout is how long the caller has to take each piece of an answer.
	writeTimeout     = 5 * time.Minute
	gatewayError     = "Afakt-Llm-Gateway-Error"
	upstreamRedirect = "upstream-redirect"
	upstreamFailed   = "upstream-unreachable"
	credentialEcho   = "credential-echo" //nolint:gosec // A code, not a credential.
)

// Forwarder sends a harness's model requests to the provider and streams the
// answers back.
type Forwarder struct {
	provider port.ModelProvider
	log      *slog.Logger
	memory   *bodyMemory
}

// NewForwarder returns a forwarder.
func NewForwarder(provider port.ModelProvider, log *slog.Logger) *Forwarder {
	return &Forwarder{provider, log, &bodyMemory{sync.Mutex{}, 0, map[string]int64{}}}
}

// Binding identifies the workload, profile and secret version approved for a request.
type Binding struct {
	Scope   port.ModelScope
	Profile llmprofile.Ref
}

// profile is empty for a name that didn't parse.
func (b Binding) profile() string {
	if b.Profile.Provider == "" {
		return ""
	}

	return b.Profile.String()
}

// Forward reads the harness's request from message, sends it with token in place
// of the harness's credential, and answers writer. It refuses a profile of another
// provider than Claude Code, because each request goes to Anthropic.
//
// ctx must end with either the caller's request or the launch. When it ends,
// every blocked call ends too. Forward then panics with [http.ErrAbortHandler],
// as it does whenever an answer can't be completed, so it has to run in the
// handler's own goroutine, once per response writer.
func (f *Forwarder) Forward(
	ctx context.Context, writer http.ResponseWriter, message io.Reader,
	token string, binding Binding,
) {
	f.answer(ctx, writer, message, binding, func(out *callerWriter) *RefusalError {
		reply := checkProvider(binding.Profile)
		if reply != nil {
			return reply
		}

		return f.forward(ctx, out, message, token)
	})
}

// checkProvider refuses a profile whose secret isn't for Anthropic.
func checkProvider(profile llmprofile.Ref) *RefusalError {
	if profile.Provider == llmprofile.ClaudeCode {
		return nil
	}

	return finalRefusal(http.StatusForbidden, "provider-unsupported",
		"the LLM gateway can't send requests for this profile's provider yet")
}

// answer runs handle, which answers the request or returns a refusal, and writes
// the request's log line. Handle can complete the binding in out. Before answer
// writes a refusal, it reads the rest of message, because a client that still
// uploads would lose the answer.
func (f *Forwarder) answer(
	ctx context.Context, writer http.ResponseWriter, message io.Reader, binding Binding,
	handle func(out *callerWriter) *RefusalError,
) {
	out := &callerWriter{ //nolint:exhaustruct_v5 // Nothing is over or closed yet.
		ResponseWriter: writer, control: http.NewResponseController(writer), started: time.Now(),
		binding: binding,
	}

	stop := context.AfterFunc(ctx, out.cut)

	complete, log := false, f.log

	defer func() {
		stop()
		out.close()
		out.record(ctx, log, complete)
	}()

	out.limit(out.control.SetReadDeadline, requestTimeout)

	reply := handle(out)
	if reply != nil {
		out.discard(message)
		abortOn(ctx.Err())

		out.reason = reply.Code
		if reply.Status >= http.StatusInternalServerError && reply.cause != nil {
			log = log.With("error", reply.cause)
		}

		reply.Write(out)
	}

	// The last bytes leave while the caller's time limit still holds.
	abortOn(out.FlushError())
	abortOn(ctx.Err())

	complete = true
}

// forward sends the request on and streams the answer, or returns a refusal. The
// caller has set the read deadline.
func (f *Forwarder) forward(
	ctx context.Context, out *callerWriter, message io.Reader, token string,
) *RefusalError {
	reserve, release := f.memory.open(out.binding.Scope.WorkloadID)
	defer release()

	request, err := Rebuild(message, token, reserve)

	abortOn(ctx.Err())

	if err != nil {
		return refused(err)
	}

	// An HTTP/1.1 server would take a later timeout for the caller leaving.
	out.limit(out.control.SetReadDeadline, 0)

	out.requestBytes = len(request.Body)
	out.route, _, _ = strings.Cut(request.Target, "?")

	response, err := f.provider.Send(ctx, out.binding.Scope, request)
	if err == nil {
		defer func() { _ = response.Body.Close() }()
	}

	abortOn(ctx.Err())

	if err != nil {
		return unreachable(err)
	}

	if response.Status == http.StatusUnauthorized {
		out.upstream = response.Status

		return finalRefusal(http.StatusForbidden, "secret-refused",
			"the model provider refused the secret of LLM profile "+out.binding.Profile.String())
	}

	header := http.Header(response.Header)
	for name := range header {
		// Only the gateway says what the gateway did.
		if strings.HasPrefix(strings.ToLower(name), "afakt-") {
			delete(header, name)
		}
	}

	check := NewEchoCheck(token)
	defer func() { out.reason = check.reason }()
	//nolint:exhaustruct_v5 // Relay reads these alone.
	check.Relay(out, &http.Response{
		StatusCode: response.Status, Header: header, Body: response.Body,
	})

	return nil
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

// unreachable is the refusal for an error of Send. Its cause goes to the log.
func unreachable(err error) *RefusalError {
	// Each cause is the error with the fixed text, without what wraps it.
	if errors.Is(err, port.ErrModelRedirect) {
		return refusal(http.StatusBadGateway, upstreamRedirect,
			"the model provider redirected the request", port.ErrModelRedirect)
	}

	if errors.Is(err, port.ErrModelCertificate) {
		return refusal(http.StatusBadGateway, upstreamFailed,
			"afakt refused the model provider's certificate", port.ErrModelCertificate)
	}

	if address, ok := errors.AsType[*port.ModelAddressError](err); ok {
		return refusal(http.StatusBadGateway, upstreamFailed,
			"afakt refused the model provider's address", address)
	}

	// The text of any other error can quote the provider's bytes, so it goes nowhere.
	network, _ := errors.AsType[net.Error](err)

	return refusal(http.StatusBadGateway, upstreamFailed,
		"the model provider gave no answer", network)
}

// callerWriter limits how long the caller can keep a write waiting.
//
// A deadline that's set after the handler returned crashes the server, so every
// deadline is set under the lock that close takes.
type callerWriter struct {
	http.ResponseWriter

	control *http.ResponseController
	binding Binding

	mu           sync.Mutex
	over, closed bool

	started, firstByte                  time.Time
	status, requestBytes, responseBytes int
	route, reason                       string
	upstream                            int // The status of an answer that a refusal replaced.
	writeFailed                         bool
}

func (w *callerWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *callerWriter) Write(data []byte) (int, error) {
	w.limit(w.control.SetWriteDeadline, writeTimeout)
	defer w.limit(w.control.SetWriteDeadline, 0)

	size, err := w.ResponseWriter.Write(data)
	if size > 0 && w.firstByte.IsZero() {
		w.firstByte = time.Now()
	}

	w.responseBytes += size
	w.writeFailed = err != nil

	return size, err //nolint:wrapcheck // A writer's errors pass unchanged.
}

// FlushError is what [http.ResponseController] calls to flush.
func (w *callerWriter) FlushError() error {
	w.limit(w.control.SetWriteDeadline, writeTimeout)
	defer w.limit(w.control.SetWriteDeadline, 0)

	err := w.control.Flush()
	w.writeFailed = err != nil

	return err //nolint:wrapcheck // A writer's errors pass unchanged.
}

func (w *callerWriter) record(ctx context.Context, log *slog.Logger, complete bool) {
	outcome := "ok"

	switch {
	case ctx.Err() != nil:
		outcome = "cancelled"
	case w.reason == credentialEcho:
		outcome = credentialEcho
	case !complete && w.writeFailed:
		outcome = "cut-caller"
	case !complete:
		outcome = "cut-upstream"
	case w.reason != "":
		outcome = "refused"
	case w.status >= http.StatusBadRequest:
		outcome = "upstream-error"
	}

	var firstByte int64
	if !w.firstByte.IsZero() {
		firstByte = w.firstByte.Sub(w.started).Milliseconds()
	}

	level := slog.LevelInfo
	if w.reason == credentialEcho {
		level = slog.LevelWarn
	}

	scope := w.binding.Scope
	log.Log(ctx, level, "model request",
		"workload_id", scope.WorkloadID, "profile", w.binding.profile(),
		"secret_id", scope.SecretID, "secret_version", scope.SecretVersion,
		"route", w.route, "status", cmp.Or(w.upstream, w.status), "reason", w.reason,
		"outcome", outcome, "first_byte_ms", firstByte,
		"duration_ms", time.Since(w.started).Milliseconds(),
		"request_bytes", w.requestBytes, "response_bytes", w.responseBytes)
}

// discard reads the rest of a refused request, under the read deadline that's set.
func (w *callerWriter) discard(message io.Reader) {
	_, err := io.CopyN(io.Discard, message, bodyLimit+httphead.Limit)
	if errors.Is(err, io.EOF) {
		// As after a whole request. Otherwise, the deadline also has to end what the
		// server itself still reads.
		w.limit(w.control.SetReadDeadline, 0)
	}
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
