// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

// The world around the proxy in a test: a guest behind real TLS, a supervisor on a socket, programs that speak HTTPS,
// the model proxy of the module models, a stand-in for the server's socket, and one for GitHub.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"codeberg.org/miekg/dns"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/httpapi/guest"
	workloadproxyapi "go.tbhb.dev/afakt/internal/httpapi/workloadproxy"
	modelproxy "go.tbhb.dev/afakt/internal/modules/models/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/connections"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	api "go.tbhb.dev/afakt/sdk/go/workloadproxy"
)

const (
	madeUp     = "a-made-up-value-that-no-log-may-have"
	workloadID = "wl_1"
	modelName  = "llm.afakt.internal"
	github     = "api.github.com"
)

var errNoSite = errors.New("no such site in the test")

// synced is a buffer that goroutines can write and read.
type synced struct {
	mutex sync.Mutex
	data  bytes.Buffer
}

func (s *synced) Write(data []byte) (int, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	count, _ := s.data.Write(data) // A buffer never fails.

	return count, nil
}

func (s *synced) String() string {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	return s.data.String()
}

// authority is a certificate authority of the test.
type authority struct {
	certificate *x509.Certificate
	key         *ecdsa.PrivateKey
}

func signed(
	t *testing.T,
	template *x509.Certificate,
	issuer *authority,
) (tls.Certificate, *authority) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil || key == nil {
		t.Error(err) // Whatever uses the empty certificate then fails.

		var none tls.Certificate

		return none, new(authority)
	}

	template.SerialNumber = big.NewInt(time.Now().UnixNano())
	template.NotBefore, template.NotAfter = time.Unix(
		0,
		0,
	), time.Date(
		9999,
		1,
		1,
		0,
		0,
		0,
		0,
		time.UTC,
	)
	template.BasicConstraintsValid = true

	parent, signer := template, key
	if issuer != nil {
		parent, signer = issuer.certificate, issuer.key
	}

	der, err := x509.CreateCertificate(rand.Reader, template, parent, &key.PublicKey, signer)
	if err != nil {
		t.Fatal(err)
	}

	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}

	var made tls.Certificate

	made.Certificate, made.PrivateKey, made.Leaf = [][]byte{der}, key, leaf

	return made, &authority{certificate: leaf, key: key}
}

func newAuthority(t *testing.T) *authority {
	t.Helper()

	var template x509.Certificate

	template.IsCA, template.KeyUsage = true, x509.KeyUsageCertSign

	_, made := signed(t, &template, nil)

	return made
}

func (a *authority) server(t *testing.T, name string) tls.Certificate {
	t.Helper()

	var template x509.Certificate

	template.DNSNames, template.KeyUsage = []string{name}, x509.KeyUsageDigitalSignature
	template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}

	made, _ := signed(t, &template, a)

	return made
}

func (a *authority) pool() *x509.CertPool {
	pool := x509.NewCertPool()
	pool.AddCert(a.certificate)

	return pool
}

// linkKeys are the keys of one boot's link to the guest, as each end gets them.
func linkKeys(t *testing.T) (handover.Document, guest.Identity) {
	t.Helper()

	var host, client x509.Certificate

	host.DNSNames, host.KeyUsage = []string{"host.test"}, x509.KeyUsageDigitalSignature
	host.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	client.KeyUsage, client.ExtKeyUsage = x509.KeyUsageDigitalSignature, []x509.ExtKeyUsage{
		x509.ExtKeyUsageClientAuth,
	}

	hostCertificate, _ := signed(t, &host, nil)
	guestCertificate, _ := signed(t, &client, nil)

	key, err := x509.MarshalPKCS8PrivateKey(hostCertificate.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}

	return handover.Document{
			WorkloadID:       workloadID,
			LLMProfile:       "claude-code:main",
			ServerSocket:     "set by the world",
			HostCertificate:  hostCertificate.Certificate[0],
			HostKey:          handover.NewKey(key),
			GuestCertificate: guestCertificate.Certificate[0],
			Credentials: []handover.Credential{
				{Name: "github", Kind: "github-token", Token: handover.NewToken(madeUp)},
			},
			AllowPrivate: nil,
			NameServers:  nil,
		},
		guest.Identity{Certificate: guestCertificate, Host: hostCertificate.Certificate[0]}
}

// fakeGuest is a guest with one task that has printed "hello", after it dropped some output, and ended with 7.
type fakeGuest struct {
	guest.Operations

	orders chan string // what the host asked of the guest
	// queries are what the guest looks up, and answers what the host says.
	queries, answers chan []byte
}

func (g fakeGuest) NextLookup(ctx context.Context) ([]byte, error) {
	select {
	case query := <-g.queries:
		return query, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("no more queries: %w", ctx.Err())
	}
}

func (g fakeGuest) AnswerLookup(answer []byte) { g.answers <- answer }

func (fakeGuest) Hello(context.Context) error { return nil }

func (g fakeGuest) SetClock(context.Context, time.Time) error {
	g.note("clock")

	return nil
}

func (g fakeGuest) CreateContainer(
	_ context.Context, create workloads.GuestContainer,
) (workloads.GuestSecurity, error) {
	g.note(fmt.Sprintf("create %+v", create))

	return create.Security, nil
}

func (g fakeGuest) StartContainer(_ context.Context, start workloads.GuestStart) (bool, error) {
	g.note("start " + start.Container + " as " + start.TaskID)

	return true, nil
}

func (g fakeGuest) SignalContainer(
	_ context.Context, name string, signal workloads.GuestSignal,
) error {
	if signal == "KILL" {
		return &workloads.GuestError{
			Kind: workloads.GuestNotFound, Reason: "no_container", Err: errNoSite,
		}
	}

	g.note("signal " + name + " " + string(signal))

	return nil
}

func (fakeGuest) Health(context.Context) (workloads.GuestHealth, error) {
	return workloads.GuestHealth{Uptime: 3 * time.Second, ContainerdReady: true}, nil
}

func (g fakeGuest) Shutdown(context.Context, time.Duration) ([]string, error) {
	g.note("shutdown")

	return []string{"workspace"}, nil
}

// A container with the name "held" doesn't end.
func (fakeGuest) ContainerExit(_ context.Context, name string) (workloads.GuestExitWaiter, error) {
	return func(ctx context.Context) (workloads.GuestContainerExit, error) {
		if name == "held" {
			<-ctx.Done()

			return workloads.GuestContainerExit{}, context.Cause(ctx)
		}

		return workloads.GuestContainerExit{
			Reason: "exited", Code: new(7), Started: time.Now(), Finished: time.Now(),
		}, nil
	}, nil
}

func (fakeGuest) Task(context.Context, string, int64) (workloads.GuestTask, error) {
	return workloads.GuestTask{Process: ended{GuestProcess: nil}, Output: new(printed)}, nil
}

func (g fakeGuest) note(order string) {
	if g.orders != nil {
		g.orders <- order
	}
}

type ended struct{ workloads.GuestProcess }

func (ended) ExitCode(context.Context) (*int, error) { return new(7), nil }

type printed struct{ done bool }

func (*printed) Missed() uint64 { return 4 }

func (p *printed) Read(_ context.Context, data []byte) (workloads.GuestStream, int, error) {
	if p.done {
		return 0, 0, io.EOF
	}

	p.done = true

	return workloads.GuestStdout, copy(data, "hello"), nil
}

func (*printed) Close() {}

// socketPair is the two ends of a connection over a Unix socket.
func socketPair(ctx context.Context, t *testing.T) (net.Conn, net.Conn) {
	t.Helper()

	var (
		config net.ListenConfig
		dialer net.Dialer
	)

	listener, err := config.Listen(ctx, "unix", socketPath(t))
	if err != nil || listener == nil {
		t.Fatal(err)

		return nil, nil
	}

	defer func() { _ = listener.Close() }()

	one, err := dialer.DialContext(ctx, "unix", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	other, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}

	return one, other
}

// shortFolder is a new folder. The system limits the length of a socket's path, which a test's own folder can pass.
func shortFolder() (string, error) {
	folder, err := os.MkdirTemp("/tmp", "proxy")
	if err != nil {
		return "", fmt.Errorf("a short folder: %w", err)
	}

	return folder, nil
}

// socketPath is the path of a socket in a new folder.
func socketPath(t *testing.T) string {
	t.Helper()

	folder, err := shortFolder()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	return filepath.Join(folder, "s")
}

// asked records the requests that a server got.
type asked struct {
	mutex    sync.Mutex
	requests []string
	headers  []http.Header
}

func (a *asked) note(request *http.Request) {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	a.requests = append(a.requests, request.Method+" "+request.URL.Path)
	a.headers = append(a.headers, request.Header.Clone())
}

func (a *asked) all() ([]string, []http.Header) {
	a.mutex.Lock()
	defer a.mutex.Unlock()

	return slices.Clone(a.requests), slices.Clone(a.headers)
}

func serverConfig(certificate tls.Certificate, oldest uint16) *tls.Config {
	var config tls.Config

	config.Certificates, config.MinVersion = []tls.Certificate{certificate}, oldest

	return &config
}

// site is a stand-in for GitHub's API.
func site(t *testing.T, roots *authority, seen *asked) *httptest.Server {
	t.Helper()

	server := httptest.NewUnstartedServer(
		http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			seen.note(request)

			switch request.URL.Path {
			case "/user":
				_, _ = io.WriteString(writer, `{"login":"octo"}`)
			case "/broken":
				writer.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(writer, `{"message":"Bad credentials"}`)
			case "/moved":
				http.Redirect(writer, request, "https://elsewhere.test/", http.StatusFound)
			default:
				writer.WriteHeader(http.StatusNotFound)
			}
		}),
	)
	server.TLS = serverConfig(roots.server(t, github), tls.VersionTLS12)
	server.StartTLS()
	t.Cleanup(server.Close)

	return server
}

// server is a stand-in for the server's socket. It has the route that would give the values of credentials.
func server(t *testing.T, seen *asked) string {
	t.Helper()

	var (
		config    net.ListenConfig
		protocols http.Protocols
	)

	path := socketPath(t)

	listener, err := config.Listen(t.Context(), "unix", path)
	if err != nil || listener == nil {
		t.Fatal(err)

		return ""
	}

	protocols.SetUnencryptedHTTP2(true)

	served := new(http.Server)
	served.Protocols = &protocols
	served.Handler = http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		seen.note(request)

		if request.URL.Path == "/v1/workloads/"+workloadID+"/credentials/values" {
			_, _ = io.WriteString(writer, madeUp)

			return
		}

		_, _ = io.WriteString(writer, "a model's answer")
	})

	go func() { _ = served.Serve(listener) }()

	t.Cleanup(func() { _ = served.Close() })

	return path
}

// outside is the dialer to the world: the stand-in for GitHub, one site that echoes, and whatever a test adds.
type outside struct {
	github, echo string
	others       map[string]string // the address of each more "name:port"

	mutex  sync.Mutex
	dialed []string
}

func (o *outside) Dial(ctx context.Context, name string, port uint16) (interface {
	net.Conn
	CloseWrite() error
}, error,
) {
	target := net.JoinHostPort(name, strconv.Itoa(int(port)))

	o.mutex.Lock()
	o.dialed = append(o.dialed, target)
	o.mutex.Unlock()

	address := map[string]string{github + ":443": o.github, "echo.test:7": o.echo}[target]
	if address == "" {
		address = o.others[target]
	}

	if address == "" {
		return nil, errNoSite
	}

	var dialer net.Dialer

	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("dial: %w", err)
	}

	tcp, ok := conn.(*net.TCPConn)
	if !ok {
		return nil, errNoSite
	}

	return tcp, nil
}

func (o *outside) targets() []string {
	o.mutex.Lock()
	defer o.mutex.Unlock()

	return slices.Clone(o.dialed)
}

// echo is a site that sends back what it gets, and ends its side once the other side has.
func echo(t *testing.T) string {
	t.Helper()

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || listener == nil {
		t.Fatal(err)

		return ""
	}

	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			go func() {
				_, _ = io.Copy(conn, conn)
				_ = conn.Close()
			}()
		}
	}()

	return listener.Addr().String()
}

// program is one connection of a program in the guest.
type program struct {
	stream  *net.UnixConn // the proxy's side
	refused chan struct{}
}

// connection is the program's connection as the proxy takes it.
func (p *program) connection(name string, port uint16) connections.Program {
	return connections.Program{
		Name: name, Port: port,
		Open: func(context.Context) (connections.Stream, error) { return p.stream, nil },
		Refuse: func(context.Context) {
			_ = p.stream.Close()

			close(p.refused)
		},
	}
}

// programs are the connections that programs make.
type programs chan connections.Program

func (p programs) Next(ctx context.Context) (connections.Program, error) {
	select {
	case made, open := <-p:
		if !open { // The test makes the guest break the protocol.
			return made, fmt.Errorf("%w: a report of the test", guestclient.ErrViolation)
		}

		return made, nil
	case <-ctx.Done():
		var none connections.Program

		return none, fmt.Errorf("no more programs: %w", ctx.Err())
	}
}

// connect is a program that connects to name and port. It returns the program's side.
func (p programs) connect(
	ctx context.Context,
	t *testing.T,
	name string,
	port uint16,
) (*net.UnixConn, *program) {
	t.Helper()

	own, far := socketPair(ctx, t)

	ownSide, ownOK := own.(*net.UnixConn)
	farSide, farOK := far.(*net.UnixConn)

	if !ownOK || !farOK {
		t.Fatal("not a Unix socket")
	}

	t.Cleanup(func() { _ = own.Close() })

	made := &program{stream: farSide, refused: make(chan struct{})}

	select {
	case p <- made.connection(name, port):
	case <-time.After(time.Minute):
		t.Fatal("the proxy takes no connections")
	}

	return ownSide, made
}

// world is a running proxy with everything around it.
type world struct {
	t        *testing.T
	module   *Module
	programs programs
	outside  *outside
	ca       *authority
	logs     *synced

	github, server *asked

	control     net.Conn       // the supervisor's end of the socket
	supervisor  *api.Client    // what the supervisor gives its orders with
	messages    *bufio.Scanner // what the proxy says
	certificate string         // the workload's authority
	orders      chan string    // what the guest was asked
	queries     chan []byte    // what the guest's programs look up
	answers     chan []byte    // what the proxy says about it
	guestEnd    net.Conn
	done        chan error // what Run returned
	early       bool
}

// start runs a proxy with the world around it. Change may change the handover before the proxy reads it.
func start(t *testing.T, change func(*handover.Document)) *world {
	t.Helper()

	return launch(t, change, false)
}

// launch is [start]. With early, the guest's connection is gone before the guest signs in.
func launch(t *testing.T, change func(*handover.Document), early bool) *world {
	t.Helper()

	around := new(world)
	around.t, around.programs, around.ca, around.logs = t, make(
		programs,
	), newAuthority(
		t,
	), new(
		synced,
	)
	around.github, around.server, around.done = new(asked), new(asked), make(chan error, 1)
	around.orders, around.early = make(chan string, 8), early
	around.queries, around.answers = make(chan []byte, 8), make(chan []byte, 8)

	roots := newAuthority(t)
	around.outside = new(outside)
	around.outside.github, around.outside.echo = site(
		t,
		roots,
		around.github,
	).Listener.Addr().
		String(),
		echo(
			t,
		)

	document, guestIdentity := linkKeys(t)
	document.ServerSocket = server(t, around.server)

	if change != nil {
		change(&document)
	}

	around.run(document, guestIdentity, roots)

	return around
}

// run starts the guest and the proxy, and waits for the proxy to say that the guest has signed in.
func (w *world) run(document handover.Document, guestIdentity guest.Identity, roots *authority) {
	t := w.t
	t.Helper()

	var sent bytes.Buffer

	err := document.Encode(&sent)
	if err != nil {
		t.Fatal(err)
	}

	hostEnd, guestEnd := socketPair(t.Context(), t)
	supervisorEnd, controlEnd := socketPair(t.Context(), t)
	w.control, w.guestEnd = supervisorEnd, guestEnd

	module, err := New(Deps{
		Handover: &sent, Log: slog.New(slog.NewJSONHandler(w.logs, nil)),
		Guests: only(hostEnd), Control: controlEnd, Outside: w.outside, Roots: roots.pool(),
	})
	if err != nil || module == nil {
		t.Fatal(err)

		return
	}

	w.module = module
	workload, profile, dial := module.Workload()

	model, err := modelproxy.New(modelproxy.Deps{
		Log: slog.New(
			slog.DiscardHandler,
		),
		WorkloadID: workload,
		Profile:    profile,
		Server:     dial,
		Hosts:      module.Hosts(),
	})
	if err != nil || model == nil {
		t.Fatal(err)

		return
	}

	module.RegisterModels(model)
	module.programs = func(*guestclient.Session) connections.Programs { return w.programs }

	err = module.RegisterSupervisor(serveOrders)
	if err != nil {
		t.Fatal(err)

		return
	}

	w.serve(module, guestEnd, guestIdentity)
	w.supervise()
}

// serveOrders serves the supervisor's orders on the containers in the guest, and on the name servers that the
// guest's lookups go to.
func serveOrders(
	containers workloads.GuestContainers, servers workloads.HostNameServers,
) (http.Handler, error) {
	orders, err := workloadproxyapi.New(workloadproxyapi.Deps{
		Containers: containers, NameServers: servers,
	})
	if err != nil {
		return nil, err
	}

	routes := http.NewServeMux()
	orders.RegisterHTTP(routes)

	return routes, nil
}

// supervise connects as the supervisor, and reads the first message.
func (w *world) supervise() {
	t := w.t
	t.Helper()

	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	transport := new(http.Transport)
	transport.Protocols = &protocols
	transport.DialContext = func(context.Context, string, string) (net.Conn, error) {
		return w.control, nil
	}

	conn, err := transport.NewClientConn(t.Context(), "http", "proxy:80")
	if err != nil {
		t.Fatal(err)
	}

	client, err := api.NewClient("http://proxy", api.WithHTTPClient(oneConnection{conn}))
	if err != nil || client == nil {
		t.Fatal(err)

		return
	}

	w.supervisor = client

	response, err := client.GetMessages(t.Context())
	if err != nil || response == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = response.Body.Close() })

	w.messages = bufio.NewScanner(response.Body)
	w.messages.Buffer(nil, workloads.MaxProxyLine)

	if w.early {
		return
	}

	first := w.message()
	if first.Type != api.MessageTypeSignedIn || first.Certificate == nil {
		t.Fatalf("the first message is %+v", first)

		return
	}

	w.certificate = *first.Certificate
}

type oneConnection struct{ conn *http.ClientConn }

func (o oneConnection) Do(request *http.Request) (*http.Response, error) {
	response, err := o.conn.RoundTrip(request)
	if err != nil {
		return nil, fmt.Errorf("give an order: %w", err)
	}

	return response, nil
}

// message reads the proxy's next message.
func (w *world) message() api.Message {
	w.t.Helper()

	var said api.Message

	if !w.messages.Scan() {
		w.t.Fatal("no more messages:", w.messages.Err())
	}

	err := json.Unmarshal(w.messages.Bytes(), &said, json.RejectUnknownMembers(true))
	if err != nil {
		w.t.Fatal(err)
	}

	return said
}

// serve runs the guest's end and the proxy until the test ends.
func (w *world) serve(
	module *Module,
	guestEnd net.Conn,
	identity guest.Identity,
) {
	t := w.t
	t.Helper()

	handler, err := guest.New(guest.Deps{Guest: fakeGuest{
		Operations: nil, orders: w.orders, queries: w.queries, answers: w.answers,
	}})
	if err != nil || handler == nil {
		t.Fatal(err)

		return
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	if w.early && guestEnd != nil {
		_ = guestEnd.Close()
	}

	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)

	go func() { served <- handler.Serve(ctx, guestEnd, identity, mux) }()

	go func() { w.done <- module.Run(ctx) }()

	t.Cleanup(func() {
		cancel()

		select {
		case failed := <-w.done:
			_ = failed // The test looks at it, if it matters.
		case <-time.After(time.Minute):
			t.Error("the proxy didn't stop")
		}

		failed := <-served
		_ = failed // The guest's end fails once its host is gone.
	})
}

// client is a program's HTTPS client, which trusts the workload's authority.
func (w *world) client() *http.Client {
	var trusted tls.Config

	// The workload's authority, and the test's for the sites that the proxy doesn't read.
	trusted.RootCAs, trusted.MinVersion = w.ca.pool(), tls.VersionTLS13
	trusted.RootCAs.AppendCertsFromPEM([]byte(w.certificate))

	transport := new(http.Transport)
	transport.TLSClientConfig = &trusted
	transport.DialContext = func(ctx context.Context, _, address string) (net.Conn, error) {
		name, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, fmt.Errorf("the address: %w", err)
		}

		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil {
			return nil, fmt.Errorf("the port: %w", err)
		}

		conn, _ := w.programs.connect(ctx, w.t, name, uint16(number))

		return conn, nil
	}
	w.t.Cleanup(transport.CloseIdleConnections)

	client := new(http.Client)
	client.Transport, client.Timeout = transport, time.Minute
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	return client
}

// get sends a request of a program, and returns the status, the headers, and the body of the answer.
func (w *world) get(client *http.Client, url, host string) (int, http.Header, string) {
	w.t.Helper()

	request, err := http.NewRequestWithContext(w.t.Context(), http.MethodGet, url, nil)
	if err != nil || request == nil {
		w.t.Fatal(err)

		return 0, nil, ""
	}

	request.Host = host
	request.Header.Set("Authorization", ownHeader)

	response, err := client.Do(request)
	if err != nil || response == nil {
		w.t.Fatal(err)

		return 0, nil, ""
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		w.t.Fatal(err)
	}

	return response.StatusCode, response.Header, string(body)
}

// nameServer is a name server on loopback over UDP, with the A record of each name that it knows.
type nameServer struct {
	address netip.AddrPort
	asked   chan string
}

func startNameServer(t *testing.T, names map[string]netip.Addr) *nameServer {
	t.Helper()

	var config net.ListenConfig

	packets, err := config.ListenPacket(t.Context(), "udp", "127.0.0.1:0")
	if err != nil || packets == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	server := &nameServer{
		address: netip.MustParseAddrPort(packets.LocalAddr().String()),
		asked:   make(chan string, 64),
	}
	done := make(chan struct{})

	go func() {
		defer close(done)

		data := make([]byte, 512)

		for {
			count, from, err := packets.ReadFrom(data)
			if err != nil {
				return
			}

			if reply := server.reply(data[:count], names); reply != nil {
				_, _ = packets.WriteTo(reply, from)
			}
		}
	}()

	t.Cleanup(func() {
		_ = packets.Close()

		<-done
	})

	return server
}

func (s *nameServer) reply(data []byte, names map[string]netip.Addr) []byte {
	message := new(dns.Msg)

	message.Data = append(make([]byte, dns.MsgPrefixSize), data...)

	if message.Unpack() != nil || len(message.Question) != 1 {
		return nil
	}

	asked := message.Question[0].Header().Name
	kind := dns.RRToType(message.Question[0])
	address, known := names[strings.TrimSuffix(asked, ".")]

	select {
	case s.asked <- asked:
	default:
	}

	reply := new(dns.Msg)
	reply.ID, reply.Response, reply.Question = message.ID, true, message.Question

	if !known {
		reply.Rcode = dns.RcodeNameError
	} else if kind == dns.TypeA {
		reply.Answer = []dns.RR{&dns.A{
			Hdr: dns.Header{Name: asked, Class: dns.ClassINET, TTL: 60}, Addr: address,
		}}
	}

	if reply.Pack() != nil {
		return nil
	}

	return reply.Data[dns.MsgPrefixSize:]
}

// lookUp is a program's lookup in the guest: the code of the proxy's answer, and its address.
func (w *world) lookUp(t *testing.T, name string) (uint16, string) {
	t.Helper()

	query := dns.NewMsg(name+".", dns.TypeA)
	if query == nil {
		panic("no such type") // nilaway doesn't see that t.Fatal ends the test
	}

	query.ID = 7

	err := query.Pack()
	if err != nil {
		t.Fatal(err)
	}

	w.queries <- query.Data[dns.MsgPrefixSize:]

	reply := new(dns.Msg)

	select {
	case answer := <-w.answers:
		reply.Data = append(make([]byte, dns.MsgPrefixSize), answer...)
	case <-time.After(time.Minute):
		t.Fatal("no answer to the lookup")
	}

	err = reply.Unpack()
	if err != nil {
		t.Fatal(err)
	}

	if len(reply.Answer) != 1 {
		return reply.Rcode, ""
	}

	record, ok := reply.Answer[0].(*dns.A)
	if !ok {
		t.Fatalf("got %v", reply.Answer[0])

		return 0, ""
	}

	return reply.Rcode, record.Addr.String()
}

// single is a port that the guest connects to once.
type single struct{ conn chan net.Conn }

// only is a port with the one connection conn, after which no more come.
func only(conn net.Conn) net.Listener {
	if conn == nil {
		panic("no connection") // nilaway doesn't know that socketPair never returns nil.
	}

	port := single{conn: make(chan net.Conn, 1)}

	port.conn <- conn

	close(port.conn)

	return port
}

func (s single) Accept() (net.Conn, error) {
	if conn, open := <-s.conn; open {
		return conn, nil
	}

	return nil, net.ErrClosed
}

func (single) Close() error   { return nil }
func (single) Addr() net.Addr { return &net.UnixAddr{Name: "guest", Net: "unix"} }
