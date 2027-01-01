// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package httpserver serves the routes of an HTTP mux on TCP addresses and a Unix socket,
// with TLS on the addresses if asked. Around every request, it refuses callers that it
// doesn't know, limits the body, and recovers from a panic, so that no handler has to
// remember a check. Its errors are application/problem+json documents.
package httpserver

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/url"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	"go.tbhb.dev/afakt/internal/platform/safego"
	"go.tbhb.dev/afakt/internal/platform/telemetry"
)

const (
	// Timeout is how long a client gets for each part of a request, without other options.
	Timeout = 5 * time.Second
	// StopLimit is how long the running requests of a server that stops get.
	StopLimit = 30 * time.Second
	// cleanup is how long the handlers of cut requests get to return.
	cleanup = 2 * time.Second
)

// ErrStopLimit says that running requests lasted past StopLimit when the server stopped.
var ErrStopLimit = errors.New("requests lasted past the limit to stop")

var (
	errStarted   = errors.New("the server has started already")
	errNowhere   = errors.New("the server has no socket and no address")
	errNotOpened = errors.New("the server has no listeners: start it, and run it once")
	errNoRoute   = errors.New("no route has the pattern")
	errTwoKinds  = errors.New("both Uncounted and WhileDraining have the pattern")
	errSocketTLS = errors.New("a server with TLS has no Unix socket")
)

// Options says where a server listens, and what it does around its routes. A route is named
// by the pattern that the mux has for it, such as "GET /api/v1/system/health". Start fails
// on a pattern that the mux doesn't have.
type Options struct {
	// Socket is the path of the Unix socket, or empty for none.
	Socket string //exhaustruct:optional
	// Runtime is the folder for afakt's own sockets, which Start makes private when Socket
	// is in it.
	Runtime string //exhaustruct:optional
	// Addresses are the host:port pairs for TCP.
	Addresses []string //exhaustruct:optional
	// PortAdvice tells a person how to choose another port when an address is in use, such as
	// "choose another with --port". Empty means no advice.
	PortAdvice string //exhaustruct:optional

	// TLS makes each of Addresses speak TLS and nothing else: TLS 1.3 at least, without
	// session tickets, and only HTTP/2. The server sets these in a copy, whatever the
	// configuration says. It leaves ClientAuth alone, so a configuration can ask for a
	// certificate and leave the judgment to Caller. Nil means no TLS. Start fails on Socket
	// together with TLS.
	TLS *tls.Config //exhaustruct:optional
	// MaxUnproven is the most connections that can be open at a time on which no request has
	// passed Caller yet. Such a connection ends after 10 seconds, whatever it sends. The next
	// one waits to be accepted. Zero means no limit.
	MaxUnproven int //exhaustruct:optional

	// Caller says who makes a request, and runs for each one, with Pattern set to the route
	// that the mux would take. A nil error means a known caller. A refusal is a
	// problemdetails.Error with its status and code, or an error that is also an http.Handler,
	// which writes its own answer. Any other error is a failure of the server. A refusal
	// ends a connection of a server with TLS or MaxUnproven only if no request on it has
	// passed yet. Nil means SocketUser.
	Caller func(*http.Request) (Caller, error) //exhaustruct:optional
	// Open has the routes that anybody can call. They don't count in Requests, so that
	// strangers can't keep the server from ending.
	Open []string //exhaustruct:optional

	// BodyLimits names the most bytes of a route's body, in place of MaxBody, or NoLimit.
	BodyLimits map[string]int64 //exhaustruct:optional
	// Streams has the routes that read and answer without a time limit. One that does both
	// at once also needs NoLimit, because a limited body arrives whole before its handler.
	Streams []string //exhaustruct:optional
	// Uncounted has the long requests, such as a worker's report. They don't delay the end
	// after Requests.Drain. Once admission is closed, a new one gets 503.
	Uncounted []string //exhaustruct:optional
	// WhileDraining has the short reads, such as the server's status. They don't delay the end
	// either, and they keep answering after admission is closed, until the server stops. No
	// pattern can be in Uncounted too.
	WhileDraining []string //exhaustruct:optional
	// Requests counts the running requests. Nil means a count of the server's own.
	Requests *Requests //exhaustruct:optional

	// Record records each request in a span and in the histogram of durations. Nil sends
	// neither anywhere. Either way, each request has a trace ID and a log line.
	Record *telemetry.HTTP //exhaustruct:optional
	// Frequent has the routes that repeat every few seconds. Their log lines are at debug
	// while nothing is wrong with the request.
	Frequent []string //exhaustruct:optional

	// HTTP2 has the settings of HTTP/2. Nil means Go's defaults. It takes effect only with TLS.
	HTTP2 *http.HTTP2Config //exhaustruct:optional
	// UnencryptedHTTP2 serves HTTP/2 without TLS alongside HTTP/1.1, for local sockets.
	UnencryptedHTTP2 bool //exhaustruct:optional

	// Zero means Timeout for the first four, and StopLimit for the last.
	HeaderTimeout time.Duration //exhaustruct:optional
	ReadTimeout   time.Duration //exhaustruct:optional
	WriteTimeout  time.Duration //exhaustruct:optional
	IdleTimeout   time.Duration //exhaustruct:optional
	StopLimit     time.Duration //exhaustruct:optional
}

// Server serves one mux. Start it once, and then run it once.
type Server struct {
	log      *slog.Logger
	mux      *http.ServeMux
	opts     Options
	problems problemdetails.Errors
	requests *Requests
	gate     *gate
	tls      *tls.Config   // A copy of the options', or nil.
	places   chan struct{} // Of MaxUnproven, or nil.

	mu        sync.Mutex
	started   bool
	listeners []net.Listener // From Start until Run takes them.
}

// New returns a server of the routes of mux, which has them all by the time of Start.
func New(log *slog.Logger, mux *http.ServeMux, opts Options) *Server {
	if opts.Caller == nil {
		opts.Caller = SocketUser
	}

	for limit, fallback := range map[*time.Duration]time.Duration{
		&opts.HeaderTimeout: Timeout, &opts.ReadTimeout: Timeout, &opts.WriteTimeout: Timeout,
		&opts.IdleTimeout: Timeout, &opts.StopLimit: StopLimit,
	} {
		if *limit == 0 {
			*limit = fallback
		}
	}

	if opts.Record == nil {
		opts.Record = telemetry.NewHTTP(nil, nil)
	}

	requests := opts.Requests
	if requests == nil {
		requests = new(Requests)
	}

	server := new(Server)
	server.log, server.mux, server.opts = log, mux, opts
	server.problems = problemdetails.Errors{Log: log}
	server.requests, server.gate = requests, newGate()

	if opts.TLS != nil {
		server.tls = secured(opts.TLS)
	}

	if opts.MaxUnproven > 0 {
		server.places = make(chan struct{}, opts.MaxUnproven)
	}

	return server
}

// Start opens every listener or none.
func (s *Server) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch {
	case s.started:
		return errStarted
	case s.opts.Socket == "" && len(s.opts.Addresses) == 0:
		return errNowhere
	case s.opts.Socket != "" && s.tls != nil:
		return errSocketTLS
	}

	err := s.checkPatterns()
	if err != nil {
		return err
	}

	s.listeners, err = listen(ctx, s.log, s.opts)
	s.started = err == nil

	return err
}

// Run serves the listeners of Start until ctx ends. That begins the stop: new requests get
// status 503, and the channel of Stopping closes. If serving ends before ctx does, Run stops
// the same way, and returns the error.
//
// Run waits up to StopLimit for every handler that has begun. It then cuts the connections
// that are still open, ends the contexts of their requests, and waits 2 seconds more for the
// handlers. It returns an error that wraps ErrStopLimit if requests lasted past the limit,
// and a handler may still run then. So whoever closes a database next has to wait for its own
// calls first. That's also so for a handler that has hijacked its connection, which can
// outlast StopLimit without an error.
func (s *Server) Run(ctx context.Context) error {
	s.mu.Lock()
	listeners := s.listeners
	s.listeners = nil
	s.mu.Unlock()

	if len(listeners) == 0 {
		return errNotOpened
	}

	if ctx.Err() != nil {
		return closeAll(listeners)
	}

	// The end of ctx doesn't end the running requests, only the limit does.
	requests, cut := context.WithCancel(context.WithoutCancel(ctx))
	defer cut()

	srv := s.httpServer(requests)
	closeUnused(srv)

	done := make(chan error, len(listeners))
	for _, listener := range listeners {
		guarded := s.guard(listener)

		go func() { done <- srv.Serve(guarded) }()

		s.log.InfoContext(ctx, "listening", "address", listener.Addr().String())
	}

	var failed error

	ended := 0

	select {
	case failed = <-done:
		ended++
	case <-ctx.Done():
	}

	stopErr := s.stop(ctx, srv, cut)

	// Shutdown closed the other listeners, so only another error says something new.
	for range len(listeners) - ended {
		err := <-done
		if !errors.Is(err, http.ErrServerClosed) {
			failed = errors.Join(failed, err)
		}
	}

	if failed != nil {
		return errors.Join(fmt.Errorf("serve HTTP: %w", failed), stopErr)
	}

	return stopErr
}

func (s *Server) httpServer(requests context.Context) *http.Server {
	srv := new(http.Server)
	srv.Handler = http.HandlerFunc(s.serve)
	srv.ConnContext, srv.HTTP2 = connContext, s.opts.HTTP2
	srv.ErrorLog = slog.NewLogLogger(s.log.Handler(), slog.LevelWarn)

	switch {
	case s.tls != nil:
		// Only HTTP/2, so a client that agrees on nothing in the handshake gets no answer.
		var protocols http.Protocols

		protocols.SetHTTP2(true)
		srv.Protocols = &protocols
		srv.ErrorLog = slog.NewLogLogger(
			reports{Handler: s.log.Handler(), log: s.log}, slog.LevelWarn,
		)
	case s.opts.UnencryptedHTTP2:
		var protocols http.Protocols

		protocols.SetHTTP1(true)
		protocols.SetUnencryptedHTTP2(true)
		srv.Protocols = &protocols
	}

	srv.BaseContext = func(net.Listener) context.Context {
		return context.WithValue(requests, stoppingKey{}, s.gate.stopping())
	}
	srv.ReadHeaderTimeout, srv.ReadTimeout = s.opts.HeaderTimeout, s.opts.ReadTimeout
	srv.WriteTimeout, srv.IdleTimeout = s.opts.WriteTimeout, s.opts.IdleTimeout
	// Otherwise net/http answers OPTIONS * before anybody checks the caller.
	srv.DisableGeneralOptionsHandler = true

	return srv
}

// stop refuses new requests, and ends srv once no request runs, or at the limit. The
// listeners stay open until then, so that a new request learns why it gets no answer.
func (s *Server) stop(ctx context.Context, srv *http.Server, cut context.CancelFunc) error {
	idle := s.gate.stop()

	until, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.opts.StopLimit)
	defer cancel()

	select {
	case <-idle:
	case <-until.Done():
	}

	// It waits for the last answers to leave.
	err := srv.Shutdown(until)
	if err == nil {
		return nil
	}

	s.log.WarnContext(ctx, "cut the connections that were open at the limit to stop", "error", err)

	_ = srv.Close() // Before cut, so that no cut answer looks whole.

	cut()

	select { // The handlers get a moment to clean up.
	case <-idle:
	case <-time.After(cleanup):
	}

	return fmt.Errorf("%w: %w", ErrStopLimit, err)
}

// serve records a request, checks it, and gives it to the mux.
func (s *Server) serve(writer http.ResponseWriter, request *http.Request) {
	// The mux says which route it would take, and no handler of it runs yet.
	handler, pattern := s.mux.Handler(request)
	ctx, record := s.opts.Record.Start(request.Context(), request.Method, pattern, request.Header)
	request = request.WithContext(ctx)

	response := &answer{ResponseWriter: writer, trace: telemetry.TraceID(ctx)}
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set(telemetry.TraceHeader, response.trace)

	if slices.Contains(s.opts.Streams, pattern) {
		response.streamed = record.Answered
	}

	defer s.ended(ctx, record, response, pattern) // After recovered has answered.
	defer s.recovered(response, request)

	leave, ok := s.gate.enter()
	if !ok {
		s.refuse(response, request, errStopping())

		return
	}

	defer leave()

	s.route(response, writer, request, handler, pattern)
}

// ended records how a request of the route with pattern ended.
func (s *Server) ended(
	ctx context.Context, record *telemetry.Request, response *answer, pattern string,
) {
	if response.status == 0 && !response.cut {
		response.status = http.StatusOK // net/http sends it for a handler that wrote nothing.
	}

	level := slog.LevelInfo
	if response.status < http.StatusBadRequest && slices.Contains(s.opts.Frequent, pattern) {
		level = slog.LevelDebug
	}

	record.End(ctx, s.log, level, response.status, response.code)
}

// route refuses a caller that the server doesn't know before anything reads the body, and
// gives the others to the mux. writer is net/http's own, under response.
func (s *Server) route(
	response *answer, writer http.ResponseWriter, request *http.Request,
	handler http.Handler, pattern string,
) {
	request.Pattern = pattern // Each route has its own proof.
	open := slices.Contains(s.opts.Open, pattern)

	caller, admitted := s.check(response, request, open)
	if !admitted {
		return
	}

	if caller != nil && caller.Release != nil {
		defer caller.Release()
	}

	if caller != nil && caller.Bound != nil {
		request = caller.Bound
	}

	if s.unmatched(response, request, handler, pattern) {
		return
	}

	end, ok := s.admit(pattern, open)
	if !ok {
		s.refuse(response, request, errStopping())

		return
	}

	defer end()

	ctx := request.Context()
	if caller != nil {
		ctx = context.WithValue(ctx, callerKey{}, *caller)
	}

	request = request.WithContext(ctx) // A copy, whose body can change.

	err := s.limit(writer, request, pattern)
	if err != nil {
		s.refuse(response, request, err)

		return
	}

	s.mux.ServeHTTP(response, request)
}

// limit gives a request the limits of the route with pattern: it takes off the time limit of
// a stream, and reads the body up to the route's limit.
func (s *Server) limit(writer http.ResponseWriter, request *http.Request, pattern string) error {
	if slices.Contains(s.opts.Streams, pattern) {
		// net/http's own writer in the handler's goroutine takes both.
		control := http.NewResponseController(writer)
		_ = control.SetReadDeadline(time.Time{})
		_ = control.SetWriteDeadline(time.Time{})
	}

	limit, named := s.opts.BodyLimits[pattern]
	if !named {
		limit = MaxBody
	}

	if limit < 0 || request.Body == http.NoBody {
		return nil
	}

	return limitBody(writer, request, limit)
}

// admit counts a request of the route with pattern, if its kind has a count. It returns
// what ends the count, and false once admission is closed.
func (s *Server) admit(pattern string, open bool) (func(), bool) {
	if pattern == "" || open || slices.Contains(s.opts.WhileDraining, pattern) {
		return func() {}, true
	}

	return s.count(pattern)
}

// count adds a request to Requests, unless admission is closed. One of an uncounted route
// only has to be admitted.
func (s *Server) count(pattern string) (func(), bool) {
	if slices.Contains(s.opts.Uncounted, pattern) {
		return func() {}, s.requests.admit()
	}

	return s.requests.Begin()
}

func errStopping() error {
	return problemdetails.New(http.StatusServiceUnavailable, "ServerStopping",
		"the server is about to stop, so try again shortly")
}

// refuse answers a request that no handler gets. It logs nothing, because none of these is a
// failure of the server.
func (s *Server) refuse(writer http.ResponseWriter, request *http.Request, err error) {
	closeUnproven(writer, request)
	s.problems.Request(writer, request, err)
}

// unmatched answers as a problem document when the request is OPTIONS *, or when the mux has
// no route for the path or none for the method. It leaves a redirect to the mux.
func (s *Server) unmatched(
	writer http.ResponseWriter, request *http.Request, handler http.Handler, pattern string,
) bool {
	// ServeMux.ServeHTTP answers OPTIONS * with a bare 400 before consulting Handler.
	if request.Method == http.MethodOptions && request.RequestURI == "*" {
		s.refuse(writer, request, problemdetails.New(http.StatusBadRequest, "InvalidRequest",
			"OPTIONS * isn't supported"))

		return true
	}

	if pattern != "" {
		return false
	}

	tried := &muxAnswer{header: http.Header{}, status: http.StatusOK}
	handler.ServeHTTP(tried, request)

	var problem error

	switch tried.status {
	case http.StatusNotFound:
		problem = problemdetails.New(tried.status, "NotFound", "no such route")
	case http.StatusMethodNotAllowed:
		writer.Header().Set("Allow", tried.header.Get("Allow"))

		problem = problemdetails.New(tried.status, "MethodNotAllowed",
			"this path takes another method")
	default:
		return false
	}

	s.refuse(writer, request, problem)

	return true
}

// muxAnswer keeps the status and the headers of an answer of the mux's own.
type muxAnswer struct {
	header http.Header
	status int
}

func (a *muxAnswer) Header() http.Header          { return a.header }
func (a *muxAnswer) WriteHeader(status int)       { a.status = status }
func (*muxAnswer) Write(data []byte) (int, error) { return len(data), nil }

// recovered answers 500 after a panic, without its text, which can hold a secret.
func (s *Server) recovered(response *answer, request *http.Request) {
	value := recover()
	if value == nil {
		return
	}

	// A handler that panics with it wants net/http to drop the connection.
	err, ok := value.(error)
	if ok && errors.Is(err, http.ErrAbortHandler) {
		response.cut = true

		panic(http.ErrAbortHandler)
	}

	s.log.ErrorContext(request.Context(), "recovered a panic",
		"place", safego.Place(), "stack", string(debug.Stack()))

	if response.status != 0 {
		response.cut, response.code = true, telemetry.Panicked

		panic(http.ErrAbortHandler) // So that a cut answer doesn't look whole.
	}

	s.problems.Response(response, request, safego.ErrPanic)
}

// answer knows whether an answer has started, and with what.
type answer struct {
	http.ResponseWriter

	trace    string                        // The answer's Afakt-Trace-Id.
	status   int                           //exhaustruct:optional // 0 until it starts.
	code     string                        //exhaustruct:optional // Of its problem, if it is one.
	cut      bool                          //exhaustruct:optional // Nothing more of it goes out.
	streamed func(status int, code string) //exhaustruct:optional // Nil unless the route streams.
}

// Problem keeps the code of the problem that the answer is.
func (a *answer) Problem(code string) { a.code = code }

// start notes the status of an answer that starts.
func (a *answer) start(status int) {
	if a.status != 0 {
		return
	}

	a.status = status
	a.Header().Set(telemetry.TraceHeader, a.trace) // A handler can have copied another's.

	if a.streamed != nil {
		a.streamed(status, a.code)
	}
}

// WriteHeader starts the answer, unless the status only informs.
func (a *answer) WriteHeader(status int) {
	if status >= http.StatusOK {
		a.start(status)
	}

	a.ResponseWriter.WriteHeader(status)
}

func (a *answer) Write(data []byte) (int, error) {
	a.start(http.StatusOK)

	return a.ResponseWriter.Write(data)
}

// Flush sends what the handler has written.
func (a *answer) Flush() {
	a.start(http.StatusOK)
	// The writers of net/http can all flush.
	_ = http.NewResponseController(a.ResponseWriter).Flush()
}

// Unwrap lets http.ResponseController reach net/http's writer.
func (a *answer) Unwrap() http.ResponseWriter { return a.ResponseWriter }

// checkPatterns fails unless the mux has each pattern that the options name, and no pattern
// is of two kinds that exclude each other.
func (s *Server) checkPatterns() error {
	var result error

	for _, pattern := range slices.Concat(s.opts.Open, s.opts.Streams, s.opts.Uncounted,
		s.opts.WhileDraining, s.opts.Frequent, slices.Sorted(maps.Keys(s.opts.BodyLimits))) {
		if !hasPattern(s.mux, pattern) {
			result = errors.Join(result, fmt.Errorf("%w %q", errNoRoute, pattern))
		}
	}

	for _, pattern := range s.opts.Uncounted {
		if slices.Contains(s.opts.WhileDraining, pattern) {
			result = errors.Join(result, fmt.Errorf("%w %q", errTwoKinds, pattern))
		}
	}

	return result
}

// hasPattern asks the mux which route a request takes that only pattern is made for. The mux
// has no list of its patterns.
func hasPattern(mux *http.ServeMux, pattern string) bool {
	const filler = "-probe-" // What stands for a wildcard.

	method, rest, found := strings.Cut(pattern, " ")
	if !found {
		method, rest = "PROBE", pattern // A route without a method takes any.
	}

	rest = strings.TrimLeft(rest, " \t")

	slash := strings.IndexByte(rest, '/')
	if slash < 0 {
		return false
	}

	segments := strings.Split(rest[slash:], "/")
	for i, segment := range segments {
		switch {
		case segment == "{$}":
			segments[i] = ""
		case strings.HasPrefix(segment, "{"), segment == "" && i > 0 && i == len(segments)-1:
			segments[i] = filler
		}
	}

	path, err := url.Parse(strings.Join(segments, "/"))
	if err != nil {
		return false
	}

	probe := new(http.Request)
	probe.Method, probe.Host, probe.URL = method, rest[:slash], path
	_, matched := mux.Handler(probe)

	return matched == pattern
}
