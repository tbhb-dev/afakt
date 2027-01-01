// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders/folderstest"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

const (
	loopback = "127.0.0.1:0"
	secret   = "made-up-secret-of-a-panic"
	limit    = 10 * time.Second // For each step that has to happen.
)

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// logs collects what a server logs, from any goroutine.
type logs struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *logs) Write(data []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	written, err := l.text.Write(data)

	return written, errors.Join(err)
}

func (l *logs) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.text.String()
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func socketPath(t *testing.T) string {
	t.Helper()

	return filepath.Join(folderstest.Short(t), "api.sock")
}

// running is a server that the test has started, and runs until it calls stop.
type running struct {
	server      *Server
	tcp, socket string             //exhaustruct:optional
	stop        context.CancelFunc //exhaustruct:optional
	ended       chan error         //exhaustruct:optional
	log         *logs              //exhaustruct:optional
}

// start runs a server of mux on a loopback address and a socket.
func start(t *testing.T, mux *http.ServeMux, opts Options) running {
	t.Helper()

	opts.Socket, opts.Addresses = socketPath(t), []string{loopback}
	log := new(logs)
	server := New(slog.New(slog.NewTextHandler(log, nil)), mux, opts)

	requireOK(t, server.Start(t.Context()))

	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	tcp := server.listeners[0].Addr().String()

	go func() { ended <- server.Run(ctx) }()

	t.Cleanup(cancel)

	return running{
		server: server, tcp: tcp, socket: opts.Socket, stop: cancel, ended: ended, log: log,
	}
}

// wait returns what Run returned.
func (r running) wait(t *testing.T) error {
	t.Helper()

	select {
	case err := <-r.ended:
		return err
	case <-time.After(limit):
		t.Fatal("the server didn't end")

		return nil
	}
}

func dial(t *testing.T, network, address string) net.Conn {
	t.Helper()

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), network, address)
	if err != nil {
		t.Fatal(err)

		return nil
	}

	requireOK(t, conn.SetDeadline(time.Now().Add(limit)))
	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

// reply is an answer as far as a test looks at it.
type reply struct {
	status int         //exhaustruct:optional
	header http.Header //exhaustruct:optional
	body   string      //exhaustruct:optional
	close  bool        //exhaustruct:optional
	err    error       //exhaustruct:optional
}

func read(reader *bufio.Reader) reply {
	response, err := http.ReadResponse(reader, nil)
	if err != nil {
		return reply{err: err}
	}

	body, err := io.ReadAll(response.Body)

	return reply{
		status: response.StatusCode, header: response.Header, body: string(body),
		close: response.Close, err: errors.Join(err, response.Body.Close()),
	}
}

// send writes a request with these header lines to conn, and returns the answer.
func send(conn net.Conn, line, body string, headers ...string) reply {
	head := strings.Join(append([]string{line + " HTTP/1.1", "Host: afakt"}, headers...), "\r\n")

	_, err := io.WriteString(conn, head+"\r\n\r\n"+body)
	if err != nil {
		return reply{err: err}
	}

	return read(bufio.NewReader(conn))
}

func length(body string) string { return "Content-Length: " + strconv.Itoa(len(body)) }

// ask sends one request with a body over a connection of its own.
func ask(t *testing.T, network, address, line, body string) reply {
	t.Helper()

	return send(dial(t, network, address), line, body, length(body))
}

// routes has a handler for each pattern that answers with the caller and the body's length.
func routes(calls *atomic.Int32, patterns ...string) *http.ServeMux {
	mux := http.NewServeMux()
	for _, pattern := range patterns {
		mux.HandleFunc(pattern, func(writer http.ResponseWriter, request *http.Request) {
			calls.Add(1)

			size, err := io.Copy(io.Discard, request.Body)
			caller, known := CallerFrom(request.Context())
			_, _ = fmt.Fprintf(writer, "actor=%s known=%t size=%d err=%v",
				caller.Actor, known, size, err)
		})
	}

	return mux
}

const (
	openRoute   = "GET /api/open"
	closedRoute = "POST /api/closed"
	streamRoute = "POST /stream"
	treePath    = "GET /tree"
	body        = `{"name":"x"}`
)

// whoCanCall serves one open route and some that aren't.
func whoCanCall(t *testing.T, calls *atomic.Int32) running {
	t.Helper()

	mux := routes(calls, openRoute, closedRoute, "POST /api/things/{id}", "GET /tree/")

	return start(t, mux, Options{Open: []string{openRoute}})
}

// Safety: a caller that the server doesn't know reaches no handler and no decoder of a route
// that isn't open, and the server reads no byte of its body.
func TestUnknownCaller(t *testing.T) {
	t.Parallel()

	calls := new(atomic.Int32)
	server := whoCanCall(t, calls)

	// A client that waits for "100 Continue" gets it only once somebody reads the body.
	for _, line := range []string{
		closedRoute, "POST /api/things/1", "POST /api/open", "PUT /api/closed",
		"POST /api/nothing", treePath, "OPTIONS *",
	} {
		got := send(dial(t, "tcp", server.tcp), line, "", length(body), "Expect: 100-continue")

		code := strings.Contains(got.body, `"code":"NotAllowed"`)
		if got.status != http.StatusForbidden || !code ||
			got.header.Get("Content-Type") != "application/problem+json" ||
			got.header.Get("Cache-Control") != "no-store" || !got.close {
			t.Errorf("%s over TCP: %d %v %s", line, got.status, got.header, got.body)
		}
	}

	if calls.Load() != 0 {
		t.Errorf("%d handlers ran", calls.Load())
	}

	// The same request of a known caller reads the body, so the check above can fail.
	own := send(dial(t, "unix", server.socket), closedRoute, "", length(body),
		"Expect: 100-continue")
	if own.status != http.StatusContinue {
		t.Errorf("own user with Expect: %d %v", own.status, own.err)
	}
}

func TestKnownCaller(t *testing.T) {
	t.Parallel()

	server := whoCanCall(t, new(atomic.Int32))

	self, err := sockets.Self()
	requireOK(t, err)

	got := ask(t, "unix", server.socket, closedRoute, body)
	want := fmt.Sprintf("actor=%s known=true size=%d err=<nil>", self, len(body))

	wrong := got.status != http.StatusOK || got.body != want
	if wrong || got.header.Get("Cache-Control") != "no-store" {
		t.Errorf("own user: %d %q, want %q", got.status, got.body, want)
	}

	open := ask(t, "tcp", server.tcp, openRoute, "")
	if open.status != http.StatusOK || !strings.HasPrefix(open.body, "actor= known=false") {
		t.Errorf("open route over TCP: %d %q", open.status, open.body)
	}

	checkKnownRoutes(t, server.socket)
}

func checkKnownRoutes(t *testing.T, socket string) {
	t.Helper()

	for line, want := range map[string]struct {
		status       int
		code, header string
	}{
		"GET /api/nothing":  {http.StatusNotFound, `"code":"NotFound"`, ""},
		"GET /api//nothing": {http.StatusTemporaryRedirect, "", ""},
		"PUT /api/closed":   {http.StatusMethodNotAllowed, `"code":"MethodNotAllowed"`, "POST"},
		"OPTIONS *":         {http.StatusBadRequest, `"code":"InvalidRequest"`, ""},
		treePath:            {http.StatusTemporaryRedirect, "", ""},
	} {
		got := ask(t, "unix", socket, line, "")

		problemType := want.code == "" ||
			got.header.Get("Content-Type") == "application/problem+json"
		if got.status != want.status || !strings.Contains(got.body, want.code) ||
			got.header.Get("Allow") != want.header || !problemType {
			t.Errorf("%s: %d %v %s", line, got.status, got.header, got.body)
		}
	}
}

// The function in the options says who calls.
func TestCallerOption(t *testing.T) {
	t.Parallel()

	calls := new(atomic.Int32)
	server := start(t, routes(calls, "GET /api/closed"), Options{
		Caller: func(request *http.Request) (Caller, error) {
			if request.Header.Get("Known") == "" {
				return Caller{}, problemdetails.New(http.StatusForbidden, "NotAllowed", "no")
			}

			return Caller{Actor: "seven"}, nil
		},
	})

	known := send(dial(t, "tcp", server.tcp), "GET /api/closed", "", "Known: yes")
	stranger := ask(t, "unix", server.socket, "GET /api/closed", "")

	if !strings.HasPrefix(known.body, "actor=seven known=true") ||
		stranger.status != http.StatusForbidden || calls.Load() != 1 {
		t.Errorf("got %q and %d", known.body, stranger.status)
	}
}

// chunked is body in one chunk, whose length the server doesn't know before it reads.
func chunked(body string) string {
	return strconv.FormatInt(int64(len(body)), 16) + "\r\n" + body + "\r\n0\r\n\r\n"
}

// Safety: no handler gets a body over its route's limit, also when it would stop reading
// before the end.
func TestBodyLimits(t *testing.T) {
	t.Parallel()

	calls := new(atomic.Int32)
	mux := routes(calls, "POST /default", "POST /small", streamRoute)
	mux.HandleFunc("POST /lazy", func(http.ResponseWriter, *http.Request) { calls.Add(1) })

	server := start(t, mux, Options{
		BodyLimits: map[string]int64{"POST /small": 4, streamRoute: NoLimit},
	})

	for _, test := range []struct {
		path   string
		size   int
		status int
	}{
		{"/default", MaxBody, http.StatusOK},
		{"/default", MaxBody + 1, http.StatusRequestEntityTooLarge},
		{"/lazy", MaxBody + 1, http.StatusRequestEntityTooLarge},
		{"/small", 4, http.StatusOK},
		{"/small", 5, http.StatusRequestEntityTooLarge},
		{"/stream", MaxBody + 1, http.StatusOK},
	} {
		body := strings.Repeat("x", test.size)

		for _, sent := range [][2]string{
			{body, length(body)}, {chunked(body), "Transfer-Encoding: chunked"},
		} {
			before := calls.Load()
			conn := dial(t, "unix", server.socket)
			answered := make(chan reply, 1)

			go func() { answered <- read(bufio.NewReader(conn)) }()

			// The server can close before it has all of a body that's too large.
			_, _ = io.WriteString(conn, "POST "+test.path+" HTTP/1.1\r\nHost: a\r\n"+sent[1]+
				"\r\n\r\n"+sent[0])

			got := <-answered
			ran := calls.Load() > before

			if got.status != test.status || ran != (test.status == http.StatusOK) {
				t.Errorf("%s with %d bytes, %.20s: %d, handler ran %t, %v",
					test.path, test.size, sent[1], got.status, ran, got.err)
			}
		}
	}
}

// A route without a time limit goes on after the limit that ends another.
func TestStreams(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	slow := func(writer http.ResponseWriter, request *http.Request) {
		size, err := io.Copy(io.Discard, request.Body)

		<-time.After(300 * time.Millisecond)

		_, _ = fmt.Fprintf(writer, "size=%d err=%v", size, err)
	}
	mux.HandleFunc("POST /timed", slow)
	mux.HandleFunc(streamRoute, slow)

	server := start(t, mux, Options{
		Streams: []string{streamRoute}, BodyLimits: map[string]int64{streamRoute: NoLimit},
		WriteTimeout: 100 * time.Millisecond,
	})

	stream := ask(t, "unix", server.socket, streamRoute, "abc")
	timed := ask(t, "unix", server.socket, "POST /timed", "abc")

	if stream.body != "size=3 err=<nil>" || timed.err == nil {
		t.Errorf("stream %d %q %v, timed %q %v", stream.status, stream.body, stream.err,
			timed.body, timed.err)
	}
}

// Safety: a panic ends in a 500 without its text, and a cut answer doesn't look whole.
func TestPanic(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /early", func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Length", "3")
		panic(secret)
	})
	mux.HandleFunc("GET /late", func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(writer, "part")
		_ = http.NewResponseController(writer).Flush()

		panic(secret)
	})
	mux.HandleFunc("GET /dropped", func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	})

	server := start(t, mux, Options{})

	dropped := ask(t, "unix", server.socket, "GET /dropped", "")
	if dropped.err == nil || strings.Contains(server.log.String(), "panic") {
		t.Errorf("a dropped connection: %d, log %s", dropped.status, server.log)
	}

	early := ask(t, "unix", server.socket, "GET /early", "")
	late := ask(t, "unix", server.socket, "GET /late", "")

	if early.status != http.StatusInternalServerError || strings.Contains(early.body, secret) ||
		!strings.Contains(early.body, `"code":"InternalError"`) {
		t.Errorf("before the answer: %d %s %v", early.status, early.body, early.err)
	}

	if late.err == nil {
		t.Errorf("after the start: a whole answer %d %q", late.status, late.body)
	}

	log := server.log.String()

	placed := strings.Contains(log, "server_internal_test.go")
	if strings.Count(log, "recovered a panic") != 2 || !placed || strings.Contains(log, secret) {
		t.Errorf("logged %s", log)
	}
}

// free says whether a server can listen on address.
func free(t *testing.T, address string) error {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", address)
	if err != nil {
		return err
	}

	return listener.Close()
}

// taken listens on a loopback address until the test ends.
func taken(t *testing.T) string {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", loopback)
	if err != nil {
		t.Fatal(err)

		return ""
	}

	t.Cleanup(func() { _ = listener.Close() })

	return listener.Addr().String()
}

// unused returns a loopback address on which nothing listens.
func unused(t *testing.T) string {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", loopback)
	if err != nil {
		t.Fatal(err)

		return ""
	}

	requireOK(t, listener.Close())

	return listener.Addr().String()
}

func newServer(mux *http.ServeMux, opts Options) *Server {
	return New(slog.New(slog.DiscardHandler), mux, opts)
}

// Safety: Start opens every listener or none.
func TestStartOpensAllOrNone(t *testing.T) {
	t.Parallel()

	first, socket := unused(t), socketPath(t)

	var both Options

	both.Addresses = []string{first, taken(t)}

	err := newServer(http.NewServeMux(), both).Start(t.Context())
	if !errors.Is(err, syscall.EADDRINUSE) {
		t.Errorf("a taken second address: %v", err)
	}

	if strings.Contains(err.Error(), "choose another") {
		t.Errorf("without PortAdvice, got advice: %v", err)
	}

	requireOK(t, free(t, first))

	// With PortAdvice, the error for a taken address includes the advice.
	var advised Options

	advised.Addresses, advised.PortAdvice = []string{taken(t)}, "choose another with --port"

	err = newServer(http.NewServeMux(), advised).Start(t.Context())
	if !errors.Is(err, syscall.EADDRINUSE) ||
		!strings.Contains(err.Error(), "choose another with --port") {
		t.Errorf("with PortAdvice: %v", err)
	}

	// Somebody else's file in the socket's place fails the last listener.
	requireOK(t, os.WriteFile(socket, nil, 0o600))

	err = newServer(http.NewServeMux(), Options{Addresses: []string{first}, Socket: socket}).
		Start(t.Context())
	if !errors.Is(err, sockets.ErrNotSocket) {
		t.Errorf("a file as the socket: %v", err)
	}

	requireOK(t, free(t, first))
}

// Run with a context that has ended closes the listeners, and the server runs only once.
func TestStartAndRun(t *testing.T) {
	t.Parallel()

	address, socket := unused(t), socketPath(t)
	opts := Options{Addresses: []string{address}, Socket: socket, Runtime: filepath.Dir(socket)}
	server := newServer(http.NewServeMux(), opts)

	early := server.Run(t.Context())

	requireOK(t, server.Start(t.Context()))

	again := server.Start(t.Context())

	second := newServer(http.NewServeMux(), Options{Socket: socket}).Start(t.Context())

	told := errors.Is(second, sockets.ErrInUse) &&
		strings.Contains(second.Error(), "another server runs")
	if !told {
		t.Errorf("a second server on the socket: %v", second)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	requireOK(t, server.Run(ctx))
	requireOK(t, free(t, address))

	_, err := os.Lstat(socket)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the socket after Run: %v", err)
	}

	if early == nil || again == nil || server.Run(t.Context()) == nil {
		t.Error("Run without Start, a second Start, or a second Run went through")
	}

	if newServer(http.NewServeMux(), Options{}).Start(t.Context()) == nil {
		t.Error("a server started without a socket and an address")
	}
}

// A socket without a folder in its path, and without Runtime, leaves the folders alone. An
// empty Runtime used to stand for the working directory.
func TestRelativeSocket(t *testing.T) {
	t.Chdir(filepath.Dir(socketPath(t))) // A relative path also has room for a socket.

	var opts Options

	opts.Socket = "api.sock"
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	server := newServer(http.NewServeMux(), opts)

	requireOK(t, server.Start(t.Context()))
	requireOK(t, server.Run(ctx))
}

// The server doesn't start in a folder that a symbolic link stands for, and it keeps a socket
// where another user could have put something in its place.
func TestFoldersAndKeptSocket(t *testing.T) {
	t.Parallel()

	if folderstest.ListDecides {
		t.Skip("TestChangedFolder and TestSocketElsewhere cover list-based checks")
	}

	folder := filepath.Dir(socketPath(t))
	link := filepath.Join(folder, "link")
	requireOK(t, os.Symlink(folder, link))

	linked := Options{Socket: filepath.Join(link, "api.sock"), Runtime: link}

	err := newServer(http.NewServeMux(), linked).Start(t.Context())
	if !errors.Is(err, syscall.ENOTDIR) {
		t.Errorf("a link in the folder's place: %v", err)
	}

	root, err := os.OpenRoot(folder)
	requireOK(t, err)
	t.Cleanup(func() { requireOK(t, root.Close()) })

	const shared = "shared"

	// The private outer directory isolates the writable socket directory.
	requireOK(t, root.Mkdir(shared, 0o700))
	requireOK(t, root.Chmod(shared, 0o777))

	left := filepath.Join(shared, "api.sock")
	path := filepath.Join(folder, left)

	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { requireOK(t, root.Remove(left)) })

	listener.SetUnlinkOnClose(false)
	requireOK(t, listener.Close())

	err = newServer(http.NewServeMux(), Options{Socket: path}).Start(t.Context())
	if !errors.Is(err, sockets.ErrKept) || !strings.Contains(err.Error(), "then delete it") {
		t.Errorf("a socket that somebody left: %v", err)
	}
}

// A handler reaches net/http's own writer, for what http.ResponseController does.
func TestResponseController(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /full", func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(writer, http.NewResponseController(writer).EnableFullDuplex())
	})

	server := start(t, mux, Options{})

	if got := ask(t, "unix", server.socket, "GET /full", ""); got.body != "<nil>" {
		t.Errorf("got %d %q", got.status, got.body)
	}
}

// A connection that's accepted while the listeners close gets closed at once.
func TestLateConnection(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		srv := new(http.Server)
		closeUnused(srv)
		requireOK(t, srv.Shutdown(t.Context()))
		synctest.Wait() // For the functions that Shutdown starts.

		client, conn := net.Pipe()
		defer func() { _ = client.Close() }()

		srv.ConnState(conn, http.StateNew)

		_, err := conn.Write(nil)
		if !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("the late connection is open: %v", err)
		}
	})
}

// A pattern in the options that the mux doesn't have is an error of Start.
func TestPatterns(t *testing.T) {
	t.Parallel()

	have := []string{
		"GET /api/health", "/any", "GET /api/things/{id}", "POST /api/things/{id}/stop",
		"GET /files/{path...}", "GET /tree/", "GET /{$}", "GET example.com/hosted",
		"GET /api/things/special",
	}
	mux := routes(new(atomic.Int32), have...)

	for _, pattern := range have {
		if !hasPattern(mux, pattern) {
			t.Errorf("the mux has %q", pattern)
		}
	}

	for _, pattern := range []string{
		"GET /api/healthz", "POST /api/health", "GET /any", "GET /api/things/{name}",
		"GET /api/things/other", "GET /files/", treePath, "/tree/", "GET /", "GET /hosted",
		"GET api", "", "GET /%zz",
	} {
		if hasPattern(mux, pattern) {
			t.Errorf("the mux doesn't have %q", pattern)
		}
	}

	const wrong = "GET /api/healthz"

	for name, opts := range map[string]Options{
		"open": {Open: []string{wrong}}, "streams": {Streams: []string{wrong}},
		"uncounted": {Uncounted: []string{wrong}}, "draining": {WhileDraining: []string{wrong}},
		"limits": {BodyLimits: map[string]int64{wrong: 1}},
	} {
		address := unused(t)
		opts.Addresses = []string{address}

		err := newServer(mux, opts).Start(t.Context())
		if err == nil || !strings.Contains(err.Error(), wrong) {
			t.Errorf("%s: %v", name, err)
		}

		requireOK(t, free(t, address))
	}
}

// limits are those of an http.Server that New and the options make.
func limits(t *testing.T, opts Options) ([4]time.Duration, *http.HTTP2Config) {
	t.Helper()

	made := newServer(http.NewServeMux(), opts).httpServer(t.Context())

	return [4]time.Duration{
		made.ReadHeaderTimeout, made.ReadTimeout, made.WriteTimeout, made.IdleTimeout,
	}, made.HTTP2
}

func TestOptions(t *testing.T) {
	t.Parallel()

	var opts Options

	got, http2 := limits(t, opts)
	if got != [4]time.Duration{Timeout, Timeout, Timeout, Timeout} || http2 != nil {
		t.Errorf("defaults: %v %v", got, http2)
	}

	streams := new(http.HTTP2Config)
	streams.MaxConcurrentStreams = 16
	opts.HTTP2 = streams
	opts.HeaderTimeout, opts.ReadTimeout, opts.WriteTimeout, opts.IdleTimeout = 1, 2, 3, 4

	got, http2 = limits(t, opts)
	if got != [4]time.Duration{1, 2, 3, 4} || http2 != streams {
		t.Errorf("options: %v %v", got, http2)
	}
}

// held answers 201 once release closes, or nothing once its request's context ends.
type held struct {
	began   chan struct{}
	release chan struct{}
	saves   atomic.Int32
}

func newHeld() *held {
	return &held{began: make(chan struct{}, 8), release: make(chan struct{}), saves: atomic.Int32{}}
}

func (h *held) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	h.saves.Add(1)

	h.began <- struct{}{}

	select {
	case <-h.release:
		writer.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(writer, "saved")
	case <-request.Context().Done():
	}
}

// later sends a request on its own goroutine.
func later(conn net.Conn, line string) <-chan reply {
	answered := make(chan reply, 1)

	go func() { answered <- send(conn, line, "", "Content-Length: 0") }()

	return answered
}

// A server that stops refuses new requests, on new and on open connections, and waits for
// the running one past the write timeout, which gets its whole answer.
func TestStopWaitsForSave(t *testing.T) {
	t.Parallel()

	const writeTimeout = 100 * time.Millisecond

	save := newHeld()
	mux := routes(new(atomic.Int32), openRoute)
	// As the server's slow save routes do, this handler extends its own write deadline.
	mux.HandleFunc("POST /api/save", func(writer http.ResponseWriter, request *http.Request) {
		err := http.NewResponseController(writer).SetWriteDeadline(time.Now().Add(limit))
		if err != nil {
			writer.WriteHeader(http.StatusInternalServerError)

			return
		}

		save.ServeHTTP(writer, request)
	})

	server := start(t, mux, Options{Open: []string{openRoute}, WriteTimeout: writeTimeout})
	kept := dial(t, "unix", server.socket)

	if first := send(kept, openRoute, ""); first.status != http.StatusOK {
		t.Fatal(first.status, first.err)
	}

	answered := later(dial(t, "unix", server.socket), "POST /api/save")

	<-save.began

	server.stop()
	refusing(t, server)

	refused(t, dial(t, "tcp", server.tcp), kept)

	// Hold the save past WriteTimeout so the test shows the answer still leaves.
	<-time.After(2 * writeTimeout)

	select {
	case err := <-server.ended:
		t.Fatal("the server ended before its request", err)
	default:
	}

	close(save.release)

	if got := <-answered; got.status != http.StatusCreated || got.body != "saved" {
		t.Errorf("the running request: %d %q %v", got.status, got.body, got.err)
	}

	requireOK(t, server.wait(t))

	log := server.log.String()
	if strings.Contains(log, "level=ERROR") || strings.Contains(log, "cut") {
		t.Errorf("logged %s", log)
	}
}

// refused fails unless each connection's next request gets 503.
func refused(t *testing.T, conns ...net.Conn) {
	t.Helper()

	for _, conn := range conns {
		got := send(conn, openRoute, "")
		if got.status != http.StatusServiceUnavailable ||
			!strings.Contains(got.body, `"code":"ServerStopping"`) {
			t.Errorf("after the stop: %d %s %v", got.status, got.body, got.err)
		}
	}
}

// refusing returns once the server takes no more requests.
func refusing(t *testing.T, server running) {
	t.Helper()

	for began := time.Now(); ; <-time.After(time.Millisecond) {
		server.server.gate.mu.Lock()
		stopped := server.server.gate.stopped
		server.server.gate.mu.Unlock()

		switch {
		case stopped:
			return
		case time.Since(began) > limit:
			t.Fatal("the server takes requests after the end of its context")
		}
	}
}

// After a drain, as cmd/ starts one on SIGHUP, the server goes on until no counted request
// runs, and then ends.
func TestSIGHUPWaitsForRequest(t *testing.T) {
	t.Parallel()

	save, watch, requests := newHeld(), newHeld(), new(Requests)
	mux := routes(new(atomic.Int32), openRoute, "GET /api/other")
	mux.Handle("POST /api/save", save)
	mux.Handle("GET /api/watch", watch)

	server := start(t, mux, Options{
		Requests: requests, Open: []string{openRoute}, Uncounted: []string{"GET /api/watch"},
		StopLimit: 100 * time.Millisecond,
	})
	watched := later(dial(t, "unix", server.socket), "GET /api/watch")

	<-watch.began

	answered := later(dial(t, "unix", server.socket), "POST /api/save")

	<-save.began

	requests.Drain(server.stop)

	other := ask(t, "unix", server.socket, "GET /api/other", "")
	if other.status != http.StatusOK || requests.Running() != 1 {
		t.Errorf("another request after SIGHUP: %d, %d counted", other.status, requests.Running())
	}

	close(save.release)

	if got := <-answered; got.status != http.StatusCreated {
		t.Errorf("the running request: %d %v", got.status, got.err)
	}

	// The watch doesn't count, so the server ends, and cuts it at the limit.
	err := server.wait(t)
	if !errors.Is(err, ErrStopLimit) {
		t.Errorf("Run: %v, want %v", err, ErrStopLimit)
	}

	if got := <-watched; got.err == nil {
		t.Errorf("the watch: %d %q", got.status, got.body)
	}
}

// Liveness: a request that runs at the limit loses its connection, its context ends, and the
// server ends.
func TestStopAtLimit(t *testing.T) {
	t.Parallel()

	long := make(chan error, 1)
	began := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /long", func(writer http.ResponseWriter, request *http.Request) {
		_, _ = io.WriteString(writer, "part")
		_ = http.NewResponseController(writer).Flush()

		close(began)
		<-request.Context().Done()

		long <- request.Context().Err() // It looks like a whole answer if it returns now.
	})

	server := start(t, mux, Options{StopLimit: time.Second, IdleTimeout: limit})
	answered := later(dial(t, "unix", server.socket), "GET /long")

	<-began

	since := time.Now()

	server.stop()

	stoppedErr := server.wait(t)
	if !errors.Is(stoppedErr, ErrStopLimit) {
		t.Errorf("Run: %v, want %v", stoppedErr, ErrStopLimit)
	}

	if waited := time.Since(since); waited < time.Second || waited > 4*time.Second {
		t.Errorf("ended after %s", waited)
	}

	if got := <-answered; got.err == nil {
		t.Errorf("a cut answer looks whole: %q", got.body)
	}

	err := <-long
	if !errors.Is(err, context.Canceled) {
		t.Errorf("the request's context: %v", err)
	}
}

// UnencryptedHTTP2 serves HTTP/2 without TLS alongside HTTP/1.1, and a streaming route
// with NoLimit reads and answers in parts past the ordinary write timeout.
func TestUnencryptedHTTP2Stream(t *testing.T) {
	t.Parallel()

	const writeTimeout = 100 * time.Millisecond

	mux := http.NewServeMux()
	mux.HandleFunc(openRoute, func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(writer, "h1-ok")
	})
	mux.HandleFunc(streamRoute, func(writer http.ResponseWriter, request *http.Request) {
		_, _ = io.Copy(io.Discard, request.Body)

		writer.WriteHeader(http.StatusOK)

		_, _ = io.WriteString(writer, "part1-")
		_ = http.NewResponseController(writer).Flush()

		<-time.After(2 * writeTimeout)

		_, _ = io.WriteString(writer, "part2")
		_ = http.NewResponseController(writer).Flush()
	})

	server := start(t, mux, Options{
		Open: []string{openRoute}, BodyLimits: map[string]int64{streamRoute: NoLimit},
		Streams: []string{streamRoute}, UnencryptedHTTP2: true,
		ReadTimeout: writeTimeout, WriteTimeout: writeTimeout,
	})

	// HTTP/1.1 still works on the same socket.
	if got := ask(t, "unix", server.socket, openRoute, ""); got.status != http.StatusOK ||
		got.body != "h1-ok" {
		t.Fatalf("HTTP/1.1 on socket: %d %q %v", got.status, got.body, got.err)
	}

	req, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, "http://unix/stream", strings.NewReader("payload"),
	)
	requireOK(t, err)

	resp, err := newH2CClient(t, server.socket).Do(req)
	if err != nil || resp == nil {
		t.Fatalf("HTTP/2 stream request: resp=%v err=%v", resp, err)

		return
	}
	defer func() { _ = resp.Body.Close() }()

	gotBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read streamed body: %v", err)
	}

	if resp.ProtoMajor != 2 || resp.StatusCode != http.StatusOK ||
		string(gotBody) != "part1-part2" {
		t.Fatalf("HTTP/2 stream: proto=%d status=%d body=%q",
			resp.ProtoMajor, resp.StatusCode, gotBody)
	}
}

func newH2CClient(t *testing.T, socket string) *http.Client {
	t.Helper()

	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	transport := new(http.Transport)
	transport.Protocols = &protocols
	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "unix", socket)
	}
	t.Cleanup(transport.CloseIdleConnections)

	client := new(http.Client)
	client.Transport = transport
	client.Timeout = limit

	return client
}

// Liveness: a connection that sent nothing doesn't hold up the end.
func TestStopBesideUnused(t *testing.T) {
	t.Parallel()

	var opts Options

	opts.Open, opts.HeaderTimeout = []string{openRoute}, limit
	server := start(t, routes(new(atomic.Int32), openRoute), opts)
	_ = dial(t, "tcp", server.tcp)
	// Connections are accepted in order, so this one's answer says that the first one is.
	got := ask(t, "tcp", server.tcp, openRoute, "")

	since := time.Now()

	server.stop()
	requireOK(t, server.wait(t))

	if waited := time.Since(since); got.status != http.StatusOK || waited > 2*time.Second {
		t.Errorf("answered %d, and ended after %s", got.status, waited)
	}
}

// Serving that ends by itself ends the server with the error, once its running request has.
func TestFailedListener(t *testing.T) {
	t.Parallel()

	save := newHeld()
	mux := http.NewServeMux()
	mux.Handle("POST /api/save", save)

	server := newServer(mux, Options{Addresses: []string{loopback}, Socket: socketPath(t)})
	requireOK(t, server.Start(t.Context()))

	tcp, socket := server.listeners[0], server.listeners[1].Addr().String()
	ended := make(chan error, 1)

	go func() { ended <- server.Run(t.Context()) }()

	answered := later(dial(t, "unix", socket), "POST /api/save")

	<-save.began
	requireOK(t, tcp.Close())
	refusing(t, running{server: server})

	close(save.release)

	got := <-answered
	err := <-ended

	if got.status != http.StatusCreated || !errors.Is(err, net.ErrClosed) {
		t.Errorf("the request: %d %v, and Run: %v", got.status, got.err, err)
	}
}
