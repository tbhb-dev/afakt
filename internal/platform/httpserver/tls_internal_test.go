// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

const (
	checkedRoute = "GET /checked"
	otherRoute   = "GET /checked/other"
	anyoneRoute  = "GET /anyone"
	heldRoute    = "GET /held"
	uploadRoute  = "POST /upload"
	marker       = "made-up-bytes-of-a-stranger"
	// The preface of HTTP/2, and two of its frames.
	preface       = "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"
	emptySettings = "\x00\x00\x00\x04\x00\x00\x00\x00\x00"
	ping          = "\x00\x00\x08\x06\x00\x00\x00\x00\x00pingpong"
)

var errDatabase = errors.New("made-up failure of a database")

// certificate makes a certificate that signs itself, for 127.0.0.1.
func certificate(t *testing.T, name string, notAfter time.Time) tls.Certificate {
	t.Helper()

	public, key, err := ed25519.GenerateKey(rand.Reader)
	requireOK(t, err)

	template := new(x509.Certificate)
	template.SerialNumber, template.Subject.CommonName = big.NewInt(1), name
	// The clock of a bubble starts in 2000.
	template.NotBefore = time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC)
	template.NotAfter = notAfter
	template.IPAddresses = []net.IP{net.IPv4(127, 0, 0, 1)}
	template.KeyUsage = x509.KeyUsageDigitalSignature
	template.ExtKeyUsage = []x509.ExtKeyUsage{
		x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth,
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, public, key)
	requireOK(t, err)

	leaf, err := x509.ParseCertificate(der)
	requireOK(t, err)

	var made tls.Certificate

	made.Certificate, made.PrivateKey, made.Leaf = [][]byte{der}, key, leaf

	return made
}

// standIn is the check of a certificate that the tests put in place of the real one. It
// reads the time from a clock that the test sets.
type standIn struct {
	mu      sync.Mutex
	now     time.Time
	removed bool
	asked   []string // The Pattern of each request that was checked.
}

func (s *standIn) set(now time.Time, removed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.now, s.removed = now, removed
}

func (s *standIn) patterns() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.asked)
}

func (s *standIn) check(request *http.Request) (Caller, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.asked = append(s.asked, request.Pattern)

	certificates := request.TLS.PeerCertificates

	switch {
	case len(certificates) == 0:
		return Caller{}, problemdetails.New(http.StatusUnauthorized, "CertificateRequired",
			"a certificate is required")
	case s.now.After(certificates[0].NotAfter):
		return Caller{}, problemdetails.New(http.StatusUnauthorized, "CertificateExpired",
			"the certificate has ended")
	case s.removed:
		return Caller{}, problemdetails.New(http.StatusForbidden, "WorkerRemoved",
			"the worker was removed")
	default:
		return Caller{ID: certificates[0].Subject.CommonName, Instance: 7}, nil
	}
}

// parties are the certificates of a test, and its check of them.
type parties struct {
	server, worker tls.Certificate
	check          *standIn
}

// noon is when the worker's certificate has an hour left.
func noon() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) }

func newParties(t *testing.T) parties {
	t.Helper()

	check := new(standIn)
	check.set(noon(), false)

	return parties{
		server: certificate(t, "server", time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)),
		worker: certificate(t, "worker-1", noon().Add(time.Hour)),
		check:  check,
	}
}

// serverConfig asks for a certificate, and doesn't judge it.
func (p parties) serverConfig() *tls.Config {
	config := new(tls.Config)
	config.Certificates = []tls.Certificate{p.server}
	config.ClientAuth = tls.RequestClientCert

	return config
}

// clientConfig trusts the server, and shows the certificates.
func (p parties) clientConfig(shown ...tls.Certificate) *tls.Config {
	roots := x509.NewCertPool()
	roots.AddCert(p.server.Leaf)

	config := new(tls.Config)
	config.MinVersion, config.RootCAs = tls.VersionTLS13, roots
	config.ServerName, config.Certificates = "127.0.0.1", shown

	return config
}

func (p parties) options() Options {
	var opts Options

	opts.TLS, opts.Caller = p.serverConfig(), p.check.check

	return opts
}

// patient gives each part of a request an hour, so that only the limits of a test end one.
func patient(opts Options) Options {
	opts.HeaderTimeout, opts.ReadTimeout = time.Hour, time.Hour
	opts.WriteTimeout, opts.IdleTimeout = time.Hour, time.Hour

	return opts
}

// client makes HTTP/2 requests over TLS, and counts the connections that it opens.
type client struct {
	http.Client

	dials atomic.Int32
}

func newClient(
	t *testing.T, config *tls.Config, dial func(context.Context) (net.Conn, error),
) *client {
	t.Helper()

	var protocols http.Protocols

	protocols.SetHTTP2(true)

	made := new(client)
	transport := new(http.Transport)
	transport.TLSClientConfig, transport.Protocols = config, &protocols
	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		made.dials.Add(1)

		return dial(ctx)
	}
	made.Transport = transport
	t.Cleanup(transport.CloseIdleConnections)

	return made
}

func tcpClient(t *testing.T, config *tls.Config, address string) *client {
	t.Helper()

	return newClient(t, config, func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", address)
	})
}

// request sends one request, and returns the answer.
func (c *client) request(ctx context.Context, line, body string) reply {
	method, path, _ := strings.Cut(line, " ")

	request, err := http.NewRequestWithContext(ctx, method, "https://127.0.0.1"+path,
		strings.NewReader(body))
	if err != nil {
		return reply{err: err}
	}

	response, err := c.Do(request)
	if err != nil {
		return reply{err: err}
	}

	raw, err := io.ReadAll(response.Body)

	return reply{
		status: response.StatusCode, header: response.Header, body: string(raw),
		close: false, err: errors.Join(err, response.Body.Close()),
	}
}

// secureMux answers with the caller. heldRoute waits until its connection ends.
func secureMux() *http.ServeMux {
	mux := http.NewServeMux()
	for _, pattern := range []string{checkedRoute, otherRoute, anyoneRoute, uploadRoute} {
		mux.HandleFunc(pattern, func(writer http.ResponseWriter, request *http.Request) {
			caller, known := CallerFrom(request.Context())
			_, _ = io.Copy(io.Discard, request.Body)
			_, _ = fmt.Fprintf(writer, "id=%s instance=%d known=%t",
				caller.ID, caller.Instance, known)
		})
	}

	mux.HandleFunc(heldRoute, func(_ http.ResponseWriter, request *http.Request) {
		<-request.Context().Done()
	})

	return mux
}

func debugLog() (*logs, *slog.Logger) {
	var options slog.HandlerOptions

	options.Level = slog.LevelDebug
	collected := new(logs)

	return collected, slog.New(slog.NewTextHandler(collected, &options))
}

// startTLS runs a server with TLS on a loopback address.
func startTLS(t *testing.T, mux *http.ServeMux, opts Options) running {
	t.Helper()

	opts.Addresses = []string{loopback}
	log, logger := debugLog()
	server := New(logger, mux, opts)

	requireOK(t, server.Start(t.Context()))

	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	address := server.listeners[0].Addr().String()

	go func() { ended <- server.Run(ctx) }()

	t.Cleanup(cancel)

	return running{server: server, tcp: address, stop: cancel, ended: ended, log: log}
}

// inMemory is a server on pipes, for the fake clock of a bubble.
type inMemory struct {
	running

	listener *pipes
}

// startPipes runs a server on pipes. Call it in a bubble, and end it with end.
func startPipes(t *testing.T, mux *http.ServeMux, opts Options) inMemory {
	t.Helper()

	listener := &pipes{conns: make(chan net.Conn), closed: make(chan struct{}), once: sync.Once{}}
	log, logger := debugLog()
	server := New(logger, mux, opts)
	server.started, server.listeners = true, []net.Listener{listener}

	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)

	go func() { ended <- server.Run(ctx) }()

	return inMemory{
		server: server, stop: cancel, ended: ended, log: log, listener: listener,
	}
}

// dial returns once the server has accepted the connection, which isn't yet to say that it
// has a place. Its connection is never nil, and is closed with an error.
func (m inMemory) dial(ctx context.Context) (net.Conn, error) {
	near, far := net.Pipe()

	select {
	case m.listener.conns <- far:
		return near, nil
	case <-m.listener.closed:
		return near, errors.Join(net.ErrClosed, near.Close())
	case <-ctx.Done():
		return near, errors.Join(context.Cause(ctx), near.Close())
	}
}

func (m inMemory) end(t *testing.T) {
	t.Helper()

	m.stop()

	err := <-m.ended
	if err != nil && !errors.Is(err, ErrStopLimit) {
		t.Errorf("Run: %v", err)
	}

	time.Sleep(time.Minute) // So that whatever still writes to a connection ends.
}

// mustDial is dial for the test's own goroutine.
func (m inMemory) mustDial(t *testing.T) net.Conn {
	t.Helper()

	conn, err := m.dial(t.Context())
	if err != nil {
		t.Fatal(err)

		return new(net.TCPConn) // Never reached, and never nil, which nilaway needs.
	}

	return conn
}

// Safety: each request is checked, also the second on one connection, and the connection
// of a caller that has proven itself stays open after a refusal.
func TestEachRequestChecked(t *testing.T) {
	t.Parallel()

	with := newParties(t)
	server := startTLS(t, secureMux(), patient(with.options()))
	worker := tcpClient(t, with.clientConfig(with.worker), server.tcp)

	for _, step := range []struct {
		line    string
		now     time.Time
		removed bool
		status  int
		body    string
	}{
		{checkedRoute, noon(), false, http.StatusOK, "id=worker-1 instance=7 known=true"},
		{checkedRoute, noon().Add(2 * time.Hour), false, http.StatusUnauthorized, `"code":"CertificateExpired"`},
		{otherRoute, noon(), true, http.StatusForbidden, `"code":"WorkerRemoved"`},
		{"GET /nothing", noon(), false, http.StatusNotFound, `"code":"NotFound"`},
		{otherRoute, noon(), false, http.StatusOK, "known=true"},
	} {
		with.check.set(step.now, step.removed)

		got := worker.request(t.Context(), step.line, "")
		if got.status != step.status || !strings.Contains(got.body, step.body) {
			t.Errorf("%s: %d %q %v", step.line, got.status, got.body, got.err)
		}
	}

	if dials := worker.dials.Load(); dials != 1 {
		t.Errorf("%d connections, so not every request was on the first", dials)
	}

	want := []string{checkedRoute, checkedRoute, otherRoute, "", otherRoute}
	if got := with.check.patterns(); !slices.Equal(got, want) {
		t.Errorf("Caller saw the patterns %q, want %q", got, want)
	}
}

// A refusal ends a connection on which nothing has passed. An open route answers it.
func TestRefusalEndsUnproven(t *testing.T) {
	t.Parallel()

	with := newParties(t)
	opts := patient(with.options())
	opts.Open, opts.MaxUnproven = []string{anyoneRoute}, 4
	server := startTLS(t, secureMux(), opts)
	nobody := tcpClient(t, with.clientConfig(), server.tcp)

	for range 2 {
		open := nobody.request(t.Context(), anyoneRoute, "")
		if open.status != http.StatusOK || !strings.Contains(open.body, "known=false") {
			t.Errorf("the open route: %d %q %v", open.status, open.body, open.err)
		}
	}

	if dials := nobody.dials.Load(); dials != 1 {
		t.Errorf("%d connections for two answers of an open route", dials)
	}

	for range 2 {
		got := nobody.request(t.Context(), checkedRoute, "")
		if got.status != http.StatusUnauthorized ||
			!strings.Contains(got.body, `"code":"CertificateRequired"`) {
			t.Errorf("without a certificate: %d %q %v", got.status, got.body, got.err)
		}
	}

	if dials := nobody.dials.Load(); dials != 2 {
		t.Errorf("%d connections, so a refusal didn't end one", dials)
	}
}

// Caller's refusal keeps its status and code. Any other error is a 500, and goes to the log.
func TestCallerErrors(t *testing.T) {
	t.Parallel()

	with := newParties(t)
	opts := with.options()
	opts.Open = []string{anyoneRoute}
	opts.Caller = func(request *http.Request) (Caller, error) {
		if request.Pattern == otherRoute {
			return Caller{}, problemdetails.New(http.StatusForbidden, "WorkerRemoved", "removed")
		}

		return Caller{}, errDatabase
	}
	server := startTLS(t, secureMux(), opts)
	worker := tcpClient(t, with.clientConfig(with.worker), server.tcp)

	refused := worker.request(t.Context(), otherRoute, "")
	open := worker.request(t.Context(), anyoneRoute, "")

	if log := server.log.String(); strings.Contains(log, "level=ERROR") {
		t.Errorf("a refusal and an open route logged %s", log)
	}

	failed := worker.request(t.Context(), checkedRoute, "")

	if refused.status != http.StatusForbidden || open.status != http.StatusOK ||
		failed.status != http.StatusInternalServerError ||
		strings.Contains(failed.body, "database") {
		t.Errorf("got %d, %d, and %d %q", refused.status, open.status, failed.status, failed.body)
	}

	if log := server.log.String(); !strings.Contains(log, "made-up failure of a database") {
		t.Errorf("the log without the failure: %s", log)
	}
}

// Safety: a client that keeps its session does a full handshake again, and the certificate
// is there for the check.
func TestNoResumption(t *testing.T) {
	t.Parallel()

	with := newParties(t)

	for name, config := range map[string]func() *tls.Config{
		"the configuration": with.serverConfig,
		"one for each handshake": func() *tls.Config {
			outer := with.serverConfig()
			outer.GetConfigForClient = func(*tls.ClientHelloInfo) (*tls.Config, error) {
				return with.serverConfig(), nil
			}

			return outer
		},
	} {
		opts := with.options()
		opts.TLS = config()
		server := startTLS(t, secureMux(), opts)
		kept := with.clientConfig(with.worker)
		kept.ClientSessionCache = tls.NewLRUClientSessionCache(0)

		for connection := range 2 {
			state := resumed(t, kept, server.tcp)
			if state == nil || state.DidResume {
				t.Errorf("%s: connection %d resumed a session", name, connection)
			}
		}
	}
}

// resumed makes one request on a connection of its own, which also reads any ticket, and
// returns the client's state of the connection.
func resumed(t *testing.T, config *tls.Config, address string) *tls.ConnectionState {
	t.Helper()

	worker := tcpClient(t, config, address)

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		"https://127.0.0.1/checked", http.NoBody)
	requireOK(t, err)

	response, err := worker.Do(request)
	if err != nil {
		t.Fatal(err)

		return nil
	}

	body, err := io.ReadAll(response.Body)
	requireOK(t, errors.Join(err, response.Body.Close()))
	worker.CloseIdleConnections()

	if !strings.Contains(string(body), "id=worker-1") {
		t.Errorf("the check saw no certificate: %d %s", response.StatusCode, body)
	}

	return response.TLS
}

// permissive allows what the server doesn't.
func (p parties) permissive() *tls.Config {
	config := p.serverConfig()
	config.MinVersion, config.MaxVersion = tls.VersionTLS12, tls.VersionTLS12
	config.NextProtos = []string{"http/1.1", "h2", "other"}
	config.SessionTicketsDisabled = false

	return config
}

// permissives are the ways to give the server a configuration that allows too much.
func (p parties) permissives() map[string]*tls.Config {
	chosen := p.permissive()
	chosen.GetConfigForClient = func(*tls.ClientHelloInfo) (*tls.Config, error) {
		return p.permissive(), nil
	}
	same := p.permissive()
	same.GetConfigForClient = func(*tls.ClientHelloInfo) (*tls.Config, error) {
		var none *tls.Config // As crypto/tls asks for the configuration above.

		return none, nil
	}

	return map[string]*tls.Config{
		"the configuration": p.permissive(), "one for each handshake": chosen,
		"a choice of none": same,
	}
}

// Safety: TLS 1.2, HTTP/1.1, and plain HTTP get nowhere, also with a configuration that
// allows them.
func TestWeakerConnections(t *testing.T) {
	t.Parallel()

	with := newParties(t)

	for name, config := range with.permissives() {
		before := len(with.check.patterns())
		opts := with.options()
		opts.TLS, opts.Open = config, []string{checkedRoute}
		server := startTLS(t, secureMux(), opts)

		weakGetNowhere(t, with, server.tcp)

		if asked := with.check.patterns()[before:]; len(asked) != 0 {
			t.Errorf("%s: checked %q", name, asked)
		}

		// The configuration does let a right client in, so the checks above can fail.
		got := tcpClient(t, with.clientConfig(with.worker), server.tcp).
			request(t.Context(), checkedRoute, "")
		if got.status != http.StatusOK {
			t.Errorf("%s: a right client got %d %v", name, got.status, got.err)
		}

		if config.MinVersion != tls.VersionTLS12 || config.SessionTicketsDisabled {
			t.Errorf("%s: the server changed the caller's configuration", name)
		}
	}
}

// weakGetNowhere tries each weaker connection to the server at address.
func weakGetNowhere(t *testing.T, with parties, address string) {
	t.Helper()

	old := with.clientConfig(with.worker)
	old.MinVersion, old.MaxVersion = tls.VersionTLS12, tls.VersionTLS12
	old.NextProtos = []string{"h2"}

	err := tls.Client(dial(t, "tcp", address), old).HandshakeContext(t.Context())
	if err == nil {
		t.Error("TLS 1.2 got through")
	}

	for _, offered := range [][]string{{"http/1.1"}, nil} {
		first := with.clientConfig(with.worker)
		first.NextProtos = offered
		secure := tls.Client(dial(t, "tcp", address), first)

		requireOK(t, secure.HandshakeContext(t.Context()))

		got := send(secure, checkedRoute, "")
		if got.err == nil {
			t.Errorf("HTTP/1.1 with %q got %d", offered, got.status)
		}
	}

	plain := ask(t, "tcp", address, checkedRoute, "")
	if plain.err == nil && plain.status != http.StatusBadRequest {
		t.Errorf("plain HTTP got %d %s", plain.status, plain.body)
	}
}

// Safety: a server has TLS or a socket, and never both.
func TestSocketWithTLS(t *testing.T) {
	t.Parallel()

	opts := newParties(t).options()
	opts.Socket, opts.Addresses = "api.sock", []string{loopback}

	server := newServer(http.NewServeMux(), opts)

	err := server.Start(t.Context())
	if !errors.Is(err, errSocketTLS) || server.listeners != nil {
		t.Errorf("Start: %v, %d listeners", err, len(server.listeners))
	}
}

// strangerSends is what a stranger can send, before or instead of a request.
func strangerSends(t *testing.T, server inMemory, with parties) {
	t.Helper()

	raw := func(data string) {
		conn := server.mustDial(t)
		watch(conn)

		_, _ = io.WriteString(conn, data) // The server can close before it has all of it.
		_ = conn.Close()
	}
	raw(marker + marker)
	raw("GET /" + marker + " HTTP/1.1\r\nHost: " + marker + "\r\n\r\n")

	for _, change := range []func(*tls.Config){
		func(config *tls.Config) { config.NextProtos = []string{marker} },
		func(config *tls.Config) {
			config.MinVersion, config.MaxVersion = tls.VersionTLS12, tls.VersionTLS12
		},
	} {
		config := with.clientConfig()
		change(config)

		conn := server.mustDial(t)

		err := tls.Client(conn, config).HandshakeContext(t.Context())
		if err == nil {
			t.Error("a handshake that has to fail went through")
		}

		_ = conn.Close()
	}

	// After the handshake, which asks a stranger for nothing.
	goAway := append([]byte{0, 0, byte(8 + len(marker)), 7, 0, 0, 0, 0, 0}, make([]byte, 8)...)

	for _, data := range [][]byte{
		[]byte(marker + marker),
		slices.Concat([]byte(preface+emptySettings), goAway, []byte(marker)),
		slices.Concat([]byte(preface+emptySettings), make([]byte, 9)), // DATA on stream 0.
	} {
		conn, _ := server.handshaken(t, with.clientConfig())

		_, _ = conn.Write(data)

		synctest.Wait()

		_ = conn.NetConn().Close()
	}
}

// Safety: strangers write no line above debug, and nothing that they sent.
func TestStrangersDontWriteLog(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		with := newParties(t)
		server := startPipes(t, secureMux(), with.options())

		strangerSends(t, server, with)
		server.silent(t)
		time.Sleep(2 * handshakeLimit)
		server.end(t)

		log := server.log.String()

		for _, never := range []string{marker, "level=WARN", "level=ERROR"} {
			if strings.Contains(log, never) {
				t.Errorf("the log has %q: %s", never, log)
			}
		}

		if !strings.Contains(log, "level=DEBUG") {
			t.Errorf("no failure reached the log, so nothing is shown: %s", log)
		}
	})
}

// failing is a listener whose first Accept fails for a moment.
type failing struct {
	net.Listener

	failed atomic.Bool
}

type temporary struct{}

func (temporary) Error() string   { return "made-up lack of files" }
func (temporary) Timeout() bool   { return false }
func (temporary) Temporary() bool { return true }

func (f *failing) Accept() (net.Conn, error) {
	if f.failed.CompareAndSwap(false, true) {
		return nil, temporary{}
	}

	return f.Listener.Accept()
}

// The server's own failures still reach the log, without the value of a panic.
func TestServerFailuresReachLog(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		with := newParties(t)
		opts := with.options()
		opts.TLS.GetCertificate = func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			panic(secret)
		}
		opts.TLS.Certificates = nil

		listener := &pipes{
			conns:  make(chan net.Conn),
			closed: make(chan struct{}),
			once:   sync.Once{},
		}
		log, logger := debugLog()
		server := New(logger, secureMux(), opts)
		server.started = true
		server.listeners = []net.Listener{&failing{Listener: listener, failed: atomic.Bool{}}}

		ctx, cancel := context.WithCancel(t.Context())
		ended := make(chan error, 1)

		go func() { ended <- server.Run(ctx) }()

		memory := inMemory{server: server, listener: listener}
		conn := memory.mustDial(t)

		err := tls.Client(conn, with.clientConfig()).HandshakeContext(t.Context())
		if err == nil {
			t.Error("the handshake went through")
		}

		cancel()
		requireOK(t, <-ended)

		got := log.String()
		accept := strings.Contains(got, "level=WARN") && strings.Contains(got, "lack of files")
		panicked := strings.Contains(got, "level=ERROR") &&
			strings.Contains(got, "tls_internal_test.go")

		if !accept || !panicked || strings.Contains(got, secret) {
			t.Errorf("logged %s", got)
		}
	})
}

// rulesMux has a route for each rule that a server keeps with TLS too.
func rulesMux(save *held) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /small", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc(streamRoute, func(writer http.ResponseWriter, request *http.Request) {
		time.Sleep(2 * Timeout)

		size, err := io.Copy(io.Discard, request.Body)
		_, _ = fmt.Fprintf(writer, "size=%d err=%v", size, err)
	})
	mux.HandleFunc("GET /early", func(http.ResponseWriter, *http.Request) { panic(secret) })
	mux.HandleFunc("GET /late", func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(writer, "part")
		_ = http.NewResponseController(writer).Flush()

		panic(secret)
	})
	mux.Handle("GET /save", save)

	return mux
}

// The limits of a body, streams, a panic, a drain, and the stop hold with TLS as without
// it.
func TestRulesWithTLS(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		with := newParties(t)
		save, requests := newHeld(), new(Requests)
		opts := with.options()
		opts.BodyLimits = map[string]int64{"POST /small": 4, streamRoute: NoLimit}
		opts.Streams, opts.Requests = []string{streamRoute}, requests
		server := startPipes(t, rulesMux(save), opts)
		worker := newClient(t, with.clientConfig(with.worker), server.dial)

		large := worker.request(t.Context(), "POST /small", "12345")
		stream := worker.request(t.Context(), streamRoute, "abc")
		early := worker.request(t.Context(), "GET /early", "")
		late := worker.request(t.Context(), "GET /late", "")

		if large.status != http.StatusRequestEntityTooLarge || stream.body != "size=3 err=<nil>" {
			t.Errorf("a large body: %d %v, a stream: %q %v",
				large.status, large.err, stream.body, stream.err)
		}

		if early.status != http.StatusInternalServerError || strings.Contains(early.body, secret) ||
			late.err == nil || strings.Contains(server.log.String(), secret) {
			t.Errorf("panics: %d %s, then %q %v", early.status, early.body, late.body, late.err)
		}

		requests.Drain(func() {})

		got := worker.request(t.Context(), "GET /save", "")
		if got.status != http.StatusServiceUnavailable {
			t.Errorf("after the drain: %d %v", got.status, got.err)
		}

		worker.CloseIdleConnections()
		server.end(t)
	})
}

// A stop refuses new requests, and the running one still gets its answer.
func TestStopWithTLS(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		with := newParties(t)
		save := newHeld()
		server := startPipes(t, rulesMux(save), with.options())
		worker := newClient(t, with.clientConfig(with.worker), server.dial)
		answered := make(chan reply, 1)

		go func() { answered <- worker.request(t.Context(), "GET /save", "") }()

		<-save.began

		server.stop()
		synctest.Wait()

		refused := worker.request(t.Context(), "GET /save", "")
		if refused.status != http.StatusServiceUnavailable {
			t.Errorf("after the stop: %d %v", refused.status, refused.err)
		}

		close(save.release)

		if got := <-answered; got.status != http.StatusCreated || got.body != "saved" {
			t.Errorf("the running request: %d %q %v", got.status, got.body, got.err)
		}

		requireOK(t, <-server.ended)

		if log := server.log.String(); strings.Contains(log, "cut the connections") {
			t.Errorf("logged %s", log)
		}

		worker.CloseIdleConnections()
		time.Sleep(time.Minute)
	})
}
