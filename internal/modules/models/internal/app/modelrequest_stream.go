// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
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

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/models/internal/httphead"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

const (
	// requestTimeout is how long the caller has to send its whole request.
	requestTimeout = 5 * time.Minute
	// answerTimeout leaves time to refuse a silent provider before the harness leaves.
	answerTimeout = 4*time.Minute + 45*time.Second
	// writeTimeout is how long the caller has to take each piece of an answer.
	writeTimeout = 5 * time.Minute
	// routeLimit is how many characters of a path the log gets. The guest writes the path.
	routeLimit     = 300
	gatewayError   = "Afakt-Llm-Gateway-Error"
	upstreamFailed = "upstream-unreachable"
	secretRefused  = "secret-refused"
)

// Provider sends model requests to their provider.
type Provider interface {
	// Send returns the head of the provider's answer, and its body. The body returns
	// [io.EOF] only when the provider ended the answer, and the caller closes it. When
	// ctx ends, the connection closes, which fails a blocked read of the body.
	//
	// The caller controls how long to wait for the head through ctx. Send never sends a
	// request twice, and returns a redirect without following it. The text of an error
	// can quote the provider's bytes. Those of [models.ErrModelCertificate] and
	// [*models.ModelAddressError] in its chain don't.
	Send(
		ctx context.Context, scope models.ModelScope, request models.ModelRequest,
	) (models.ModelResponse, io.ReadCloser, error)
}

// Forwarder sends a harness's model requests to the provider and streams the
// answers back.
type Forwarder struct {
	provider Provider
	log      *slog.Logger
	timedOut func(context.Context)
	memory   *bodyMemory
}

// NewForwarder returns a forwarder.
func NewForwarder(
	provider Provider, log *slog.Logger, timedOut func(context.Context),
) *Forwarder {
	return &Forwarder{provider, log, timedOut, &bodyMemory{sync.Mutex{}, 0, map[string]int64{}}}
}

// Binding identifies the workload, profile and secret version approved for a request.
type Binding struct {
	Scope   models.ModelScope
	Profile models.Ref
}

// profile is empty for a name that didn't parse.
func (b Binding) profile() string {
	if b.Profile.Provider == "" {
		return ""
	}

	return b.Profile.String()
}

// Forward reads the harness's request from message, sends it to the host of the
// profile's provider with the credential of secretValue in place of the harness's
// placeholder, and answers writer. For Claude Code, secretValue is the token. For
// Codex, it's the file auth.json. It refuses a profile of another provider.
//
// ctx must end with either the caller's request or the launch. When it ends,
// every blocked call ends too. Forward then panics with [http.ErrAbortHandler],
// as it does whenever an answer can't be completed, so it has to run in the
// handler's own goroutine, once per response writer.
func (f *Forwarder) Forward(
	ctx context.Context, writer http.ResponseWriter, message io.Reader,
	secretValue string, binding Binding,
) {
	f.answer(ctx, writer, message, binding, func(out *callerWriter) *RefusalError {
		reply := checkProvider(binding.Profile)
		if reply != nil {
			return reply
		}

		return f.forward(ctx, out, message, func() (string, error) { return secretValue, nil })
	})
}

// providerHosts has the default host of each provider that the gateway can send to.
var providerHosts = map[models.Provider]string{ //nolint:gochecknoglobals,exhaustive // Those it sends to.
	models.ClaudeCode: "api.anthropic.com",
	models.Codex:      "chatgpt.com",
	models.Agy:        agyHost,
}

// checkProvider refuses a profile of a provider without a host.
func checkProvider(profile models.Ref) *RefusalError {
	if providerHosts[profile.Provider] != "" {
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
// caller has set the read deadline, and checkProvider has passed the profile.
func (f *Forwarder) forward(
	ctx context.Context, out *callerWriter, message io.Reader,
	secretValue func() (string, error),
) *RefusalError {
	reserve, release := f.memory.open(out.binding.Scope.WorkloadID)
	defer release()

	request, err := Rebuild(message, out.credential(secretValue), reserve)

	abortOn(ctx.Err())

	if err != nil {
		return refused(err)
	}

	// An HTTP/1.1 server would take a later timeout for the caller leaving.
	out.limit(out.control.SetReadDeadline, 0)

	out.requestBytes = len(request.Body)
	out.route, _, _ = strings.Cut(request.Target, "?")
	out.route = out.route[:min(len(out.route), routeLimit)] // A target is ASCII.

	deadline := out.started.Add(answerTimeout + out.renewalTime)
	left := time.Until(deadline)

	reply := checkDispatch(out.binding.Profile, out.expiresAt, left)
	if reply != nil {
		return reply
	}

	upstream, cancel := context.WithCancel(ctx)
	defer cancel()

	scope := out.binding.Scope
	scope.Host = hostOf(out.binding.Profile.Provider, request.Target)

	timer := time.AfterFunc(left, cancel)
	response, body, err := f.provider.Send(upstream, scope, request)
	arrived := time.Now()
	stopped := timer.Stop()

	if err == nil {
		defer func() { _ = body.Close() }()
	}

	abortOn(ctx.Err())

	if !stopped || !arrived.Before(deadline) {
		f.timedOut(ctx)

		return refusal(http.StatusGatewayTimeout, "upstream-timeout",
			"the model provider didn't start its answer in time", nil)
	}

	if err != nil {
		return unreachable(err)
	}

	out.judge(response.Status)
	relay(out, response, body)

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
	if errors.Is(err, models.ErrModelCertificate) {
		return refusal(http.StatusBadGateway, upstreamFailed,
			"afakt refused the model provider's certificate", models.ErrModelCertificate)
	}

	if address, ok := errors.AsType[*models.ModelAddressError](err); ok {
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

	started, firstByte, expiresAt       time.Time
	renewalTime                         time.Duration
	status, requestBytes, responseBytes int
	route, reason                       string
	writeFailed                         bool

	note func(refused bool) // Nil for a request without the secret.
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

	return size, err
}

// FlushError is what [http.ResponseController] calls to flush.
func (w *callerWriter) FlushError() error {
	w.limit(w.control.SetWriteDeadline, writeTimeout)
	defer w.limit(w.control.SetWriteDeadline, 0)

	err := w.control.Flush()
	w.writeFailed = err != nil

	return err
}

// judge keeps what the status of the provider's answer says about the secret.
func (w *callerWriter) judge(status int) {
	refused := status == http.StatusUnauthorized

	// Another error, such as an overload, says nothing about the secret.
	if w.note == nil || (!refused && status >= http.StatusMultipleChoices) {
		return
	}

	w.note(refused)

	if refused {
		w.reason = secretRefused
	}
}

func (w *callerWriter) record(ctx context.Context, log *slog.Logger, complete bool) {
	outcome := "ok"

	switch {
	case ctx.Err() != nil:
		outcome = "cancelled"
	case !complete && w.writeFailed:
		outcome = "cut-caller"
	case !complete:
		outcome = "cut-upstream"
	case w.reason != "" && w.reason != secretRefused:
		outcome = "refused"
	case w.status >= http.StatusBadRequest:
		outcome = "upstream-error"
	}

	var firstByte int64
	if !w.firstByte.IsZero() {
		firstByte = w.firstByte.Sub(w.started).Milliseconds()
	}

	scope := w.binding.Scope
	// This line ends the request in the log, so the server's own line of it is at debug.
	log.InfoContext(ctx, "model request",
		"workload_id", scope.WorkloadID, "profile", w.binding.profile(),
		"secret_id", scope.SecretID, "secret_version", scope.SecretVersion,
		"route", w.route, "status", w.status, "reason", w.reason,
		"outcome", outcome, "first_byte_ms", firstByte,
		"duration_ms", time.Since(w.started).Milliseconds(), "trace_id", telemetry.Recorded(ctx),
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
