// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	guestapi "go.tbhb.dev/afakt/internal/httpapi/guest"
	workloadproxyapi "go.tbhb.dev/afakt/internal/httpapi/workloadproxy"
	modelproxy "go.tbhb.dev/afakt/internal/modules/models/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/bootfiles"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/egress"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

const (
	testToken    = "test-token-which-must-stay-out-of-the-guest"
	proxyFixture = "proxy-test-github"
	testLimit    = 10 * time.Second
	testProfile  = "claude-code:main"
)

var (
	errFixtureCA         = errors.New("missing stand-in GitHub CA")
	errFixtureSite       = errors.New("unexpected stand-in site")
	errFixtureConnection = errors.New("unexpected stand-in connection type")
	errFixtureSecret     = errors.New("a workload file contained the token")
)

func TestMain(m *testing.M) {
	var run func() error

	switch filepath.Base(os.Args[0]) {
	case proxyFixture:
		run = githubProxy
	case supervisorFixture:
		run = runFixtureParent
	default:
		how, broken := strings.CutPrefix(filepath.Base(os.Args[0]), brokenProxy)
		if !broken {
			os.Exit(m.Run())
		}

		run = func() error { return serveBroken(how) }
	}

	err := run()
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)

		os.Exit(1)
	}

	os.Exit(0)
}

func TestSuperviseNormalUse(t *testing.T) {
	t.Parallel()

	for _, variant := range []struct {
		name  string
		host  string
		proxy func(*testing.T, string) string
	}{
		{"model with the built proxy", egress.ModelName, realProxy},
		{"GitHub with a test dialer in the proxy subprocess", "api.github.com", fixtureProxy},
	} {
		t.Run(variant.name, func(t *testing.T) {
			t.Parallel()

			verifySupervision(t, variant.host, variant.proxy)
		})
	}
}

func TestSuperviseWithoutModelProfile(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	instance := fixture.instance(ctx, http.StatusOK)
	instance.Receipt.LLMProfile = ""

	booted, err := fixture.supervisor.Supervise(ctx, instance)
	if err != nil || booted == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(booted.Close)

	create := receive(ctx, t, fixture.guest.created)
	if create == nil {
		t.Fatal("the guest did not receive a container")

		return
	}

	if !slices.Equal(create.Args, instance.Receipt.Command) {
		t.Fatal("the guest did not receive the claimed command")
	}

	if slices.Contains(create.Names, egress.ModelName) {
		t.Error("the guest received the model name without a model profile")
	}

	shutIn, ok := booted.(*session)
	if !ok {
		t.Fatal("unexpected session type")

		return
	}

	verifyShutIn(t, shutIn.proxy.process.Pid)
}

// verifyShutIn is the safety property that the built program applies its sandbox: it has one seccomp filter more than
// this process. Only Linux says so in procfs.
func verifyShutIn(t *testing.T, pid int) {
	t.Helper()

	filters := func(process string) int {
		status, err := fs.ReadFile(os.DirFS("/proc"), process+"/status")
		if err != nil {
			t.Fatal(err)
		}

		_, after, found := strings.Cut(string(status), "Seccomp_filters:")
		line, _, _ := strings.Cut(after, "\n")

		count, err := strconv.Atoi(strings.TrimSpace(line))
		if !found || err != nil {
			t.Fatal("procfs doesn't count the seccomp filters")
		}

		return count
	}

	_, err := os.Stat("/proc/self/status")
	if errors.Is(err, fs.ErrNotExist) {
		return
	}

	if own, proxy := filters("self"), filters(strconv.Itoa(pid)); proxy <= own {
		t.Errorf("the proxy has %d seccomp filters, and this process %d", proxy, own)
	}
}

func verifySupervision(t *testing.T, host string, proxy func(*testing.T, string) string) {
	t.Helper()

	ctx, fixture := newWorld(t, proxy)
	instance := fixture.instance(ctx, http.StatusOK)
	exits := make(chan int, 1)
	instance.Exited = func(code int) { exits <- code }

	got, err := fixture.supervisor.Supervise(ctx, instance)
	if err != nil || got == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(got.Close)

	sessionState, ok := got.(*session)
	if !ok {
		t.Fatal("unexpected session type")
	}

	create := receive(ctx, t, fixture.guest.created)
	if create == nil {
		t.Fatal("no container created")

		return
	}

	verifyContainer(t, *create, instance.Receipt)
	fixture.noSecretInProcess(sessionState.proxy.process.Pid)

	status, answer := fixture.request(ctx, create.CACertificate, host)
	if status != http.StatusOK || answer != "authorized\n" {
		t.Errorf("got response status %d and %d bytes", status, len(answer))
	}

	if leaks([]byte(answer)) {
		t.Fatal("the response contained the token")
	}

	verifySession(ctx, t, fixture, sessionState, create.Name, exits)
	fixture.noSecretInFiles()
}

func verifySession(
	ctx context.Context,
	t *testing.T,
	fixture *world,
	sessionState *session,
	container string,
	exits <-chan int,
) {
	t.Helper()

	health, err := sessionState.Health(ctx, guestv1.HealthParams{UnderscoreMeta: nil})
	if err != nil || health.UptimeMs != 1000 {
		t.Errorf("health: %+v, %v", health, err)
	}

	_, err = sessionState.Signal(ctx, guestv1.SignalParams{
		Container:      &container,
		Signal:         guestv1.SignalNameTERM,
		TaskId:         nil,
		UnderscoreMeta: nil,
	})
	if err != nil {
		t.Errorf("signal: %v", err)
	}

	close(fixture.guest.exited)

	if code := receive(ctx, t, exits); code == nil || *code != 7 {
		t.Errorf("exit code = %v, want 7", code)
	}

	err = sessionState.Save(ctx)
	if err != nil {
		t.Errorf("save after the command exited: %v", err)
	}

	receive(ctx, t, sessionState.Ended())

	err = sessionState.Err()
	if err != nil {
		t.Fatalf("unexpected result: %v", err)
	}
}

func TestSuperviseRefusesStart(t *testing.T) {
	t.Parallel()

	for _, variant := range []struct {
		name    string
		status  int
		stopped bool
		want    string
	}{
		{"stop in the server", http.StatusConflict, false, "HTTP 409"},
		{"stop in the receipt", http.StatusOK, true, "claimed instance has a stop"},
		{"incomplete credentials", http.StatusCreated, false, "HTTP 201"},
	} {
		t.Run(variant.name, func(t *testing.T) {
			t.Parallel()

			ctx, fixture := newWorld(t, realProxy)
			instance := fixture.instance(ctx, variant.status)
			instance.Receipt.Stopped = variant.stopped
			listener := &observedListener{Listener: instance.Guest, accepts: 0}
			instance.Guest = listener

			sessionState, err := fixture.supervisor.Supervise(ctx, instance)
			if sessionState != nil {
				t.Cleanup(sessionState.Close)
			}

			if sessionState != nil || err == nil || !strings.Contains(err.Error(), variant.want) {
				t.Fatal("the supervisor did not report the credential refusal")
			}

			if listener.accepts != 0 {
				t.Fatal("the supervisor accepted the guest after a refusal")
			}

			if leaks([]byte(err.Error())) {
				t.Fatal("the error exposed the token")
			}

			fixture.noSecretInFiles()
		})
	}
}

func TestReceiptDeadlineWithoutServer(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var receipt workloads.Receipt

		receipt.Deadline = time.Now().Add(time.Second)

		ctx, cancel := lifetime(t.Context(), receipt)
		defer cancel()

		select {
		case <-ctx.Done():
			t.Fatal("the workload ended before its deadline")
		default:
		}

		<-ctx.Done()

		if !errors.Is(ctx.Err(), context.DeadlineExceeded) || !time.Now().Equal(receipt.Deadline) {
			t.Fatal("the workload did not end on the receipt's deadline")
		}
	})
}

type observedListener struct {
	net.Listener

	accepts int
}

func (l *observedListener) Accept() (net.Conn, error) {
	l.accepts++

	return l.Listener.Accept()
}

type world struct {
	t          *testing.T
	dir        string
	supervisor Supervisor
	guest      *testGuest
	host       bootfiles.Identity
	peer       guestapi.Identity
	dialed     net.Conn // the guest's end of the connection of the latest instance
}

func newWorld(t *testing.T, proxy func(*testing.T, string) string) (context.Context, *world) {
	t.Helper()

	// Real Unix sockets and a subprocess require an external I/O deadline.
	ctx, cancel := context.WithTimeout(t.Context(), testLimit)
	t.Cleanup(cancel)

	dir := t.TempDir()
	host := certificate(t, "host.test", x509.ExtKeyUsageServerAuth)
	guest := certificate(t, "guest.test", x509.ExtKeyUsageClientAuth)

	files, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = files.Close() })

	log, err := files.Create("proxy.log")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = log.Close() })

	return ctx, &world{
		t: t, dir: dir, supervisor: Supervisor{Proxy: proxy(t, dir), Stderr: log},
		guest: &testGuest{
			Operations:  nil,
			created:     make(chan workloads.GuestContainer, 1),
			started:     make(chan struct{}, 2),
			exited:      make(chan struct{}),
			output:      new(testOutput),
			connections: make(chan *testConnection),
			accepted:    make(chan *testConnection, 1),
		},
		host:   bootfiles.Identity{Certificate: host, Guest: guest.Certificate[0]},
		peer:   guestapi.Identity{Certificate: guest, Host: host.Certificate[0]},
		dialed: nil,
	}
}

func (fixture *world) instance(ctx context.Context, status int) vmprovider.Boot {
	fixture.t.Helper()

	guest := localSocket(ctx, fixture.t, "guest")

	server := localSocket(ctx, fixture.t, "link")
	if guest == nil || server == nil {
		fixture.t.Fatal("the test sockets are unavailable")

		var absent vmprovider.Boot

		return absent
	}

	fixture.serveLink(server, status)
	fixture.serveGuest(ctx, guest)

	return vmprovider.Boot{
		ID: "wl_1",
		Claim: workloads.Claim{
			InstanceID:  "instance-1",
			WorkerID:    "worker-1",
			Run:         13,
			Reservation: 31,
		},
		Guest:        guest,
		Identity:     fixture.host,
		Create:       containerCreate(),
		AllowPrivate: nil,
		Model:        nil,
		SignedIn:     nil,
		OnAttach:     nil,
		Created:      nil,
		Ran:          nil,
		Exited:       nil,
		Receipt: workloads.Receipt{
			Control:    0,
			Run:        13,
			ClaimedAt:  time.Time{},
			Deadline:   time.Time{},
			ExpiresAt:  time.Time{},
			Stopped:    false,
			Command:    []string{"/bin/sh", "-c", "run the claimed command"},
			LLMProfile: testProfile,
		},
		ServerSocket: server.Addr().String(),
	}
}

func containerCreate() workloads.GuestContainer {
	return workloads.GuestContainer{
		Name:   "main",
		Disk:   "image",
		Digest: "sha256:" + strings.Repeat("a", 64),
		User:   "1000",
		Args:   []string{"/bin/sh", "-c", "run the claimed command"},
		Security: workloads.GuestSecurity{
			Main: "none",
			Exec: "none",
		},
		WorkingDir: "/workspace",
		Names:      nil, ImageEnv: nil, Env: nil, CACertificate: "",
		Hold: false, TTY: false, Stdin: false,
	}
}

func (fixture *world) serveLink(server net.Listener, status int) {
	fixture.t.Helper()

	var protocols http.Protocols
	protocols.SetUnencryptedHTTP2(true)

	link := new(http.Server)
	link.Protocols = &protocols

	link.Handler = http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/v1/workload-instances/instance-1/credentials":
			refuseOrSendCredentials(writer, request, status)
		case "/v1/llm/requests":
			answerModel(writer, request)
		default:
			writer.WriteHeader(http.StatusNotFound)
		}
	})
	go func() { _ = link.Serve(server) }()

	fixture.t.Cleanup(func() { _ = link.Close() })
}

func (fixture *world) serveGuest(ctx context.Context, listener net.Listener) {
	fixture.t.Helper()

	dialer := new(net.Dialer)

	peer, err := dialer.DialContext(ctx, "unix", listener.Addr().String())
	if err != nil {
		fixture.t.Fatal(err)
	}

	fixture.t.Cleanup(func() { _ = peer.Close() })

	fixture.dialed = peer

	handler, err := guestapi.New(guestapi.Deps{Guest: fixture.guest})
	if err != nil {
		fixture.t.Fatal(err)
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	go func() { _ = handler.Serve(ctx, peer, fixture.peer, mux) }()
}

func localSocket(ctx context.Context, t *testing.T, name string) net.Listener {
	t.Helper()

	// Keep the Unix socket path short under Bazel's long test temporary paths.
	dir, err := os.MkdirTemp("/tmp", "afakt-")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	listener, err := new(net.ListenConfig).Listen(ctx, "unix", filepath.Join(dir, name))
	if err != nil || listener == nil {
		t.Fatal(err)

		return nil
	}

	t.Cleanup(func() { _ = listener.Close() })

	return listener
}

func refuseOrSendCredentials(writer http.ResponseWriter, request *http.Request, status int) {
	query := request.URL.Query()
	if request.Method != http.MethodGet || query.Get("id") != "worker-1" ||
		query.Get("run") != "13" || query.Get("reservation") != "31" {
		writer.WriteHeader(http.StatusBadRequest)

		return
	}

	writer.Header().Set("Content-Type", "application/json")
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(status)
	_, _ = fmt.Fprintf(
		writer,
		`{"credentials":[{"name":"github","kind":"github-token","token":%q}]}`,
		testToken,
	)
}

func answerModel(writer http.ResponseWriter, request *http.Request) {
	head := request.Header

	harness, err := http.ReadRequest(bufio.NewReader(request.Body))
	if err != nil || request.Method != http.MethodPost || head.Get("Afakt-Workload-Id") != "wl_1" ||
		head.Get(
			"Afakt-Profile",
		) != "claude-code:main" || head.Get("X-Forwarded-Host") != egress.ModelName {
		writer.WriteHeader(http.StatusBadRequest)

		return
	}

	defer func() { _ = harness.Body.Close() }()

	if harness.URL.Path != "/private" ||
		harness.Header.Get("Authorization") != "Bearer placeholder" {
		writer.WriteHeader(http.StatusForbidden)

		return
	}

	_, _ = io.WriteString(writer, "authorized\n")
}

func verifyContainer(t *testing.T, create workloads.GuestContainer, receipt workloads.Receipt) {
	t.Helper()

	if create.TTY || create.Stdin || create.Hold || !slices.Equal(create.Args, receipt.Command) {
		t.Fatal("the container did not get the receipt's command")
	}

	verifyTrust(t, create)
}

func verifyTrust(t *testing.T, create workloads.GuestContainer) {
	t.Helper()

	ca := x509.NewCertPool()
	if !ca.AppendCertsFromPEM([]byte(create.CACertificate)) ||
		!slices.Contains(create.Names, egress.ModelName) {
		t.Fatal("the guest did not receive the model name and proxy authority")
	}

	for _, entry := range []string{
		"ANTHROPIC_BASE_URL=https://llm.afakt.internal", "CLAUDE_CODE_OAUTH_TOKEN=placeholder",
		"NODE_EXTRA_CA_CERTS=/.afakt/ca/afakt.pem", "CURL_CA_BUNDLE=/.afakt/ca/bundle.pem",
		"SSL_CERT_FILE=/.afakt/ca/bundle.pem", "GIT_SSL_CAINFO=/.afakt/ca/bundle.pem",
	} {
		if !slices.Contains(create.Env, entry) {
			t.Errorf("the guest is missing %s", entry)
		}
	}

	if leaks(fmt.Append(nil, create)) {
		t.Fatal("the guest's container definition exposed a token")
	}
}

type testGuest struct {
	guestapi.Operations

	created     chan workloads.GuestContainer
	started     chan struct{} // has one value for each start
	exited      chan struct{}
	output      *testOutput
	connections chan *testConnection
	accepted    chan *testConnection
}

func (g *testGuest) Task(context.Context, string, int64) (workloads.GuestTask, error) {
	var process testProcess

	process.exited = g.exited

	return workloads.GuestTask{Process: process, Output: g.output}, nil
}

func (g *testGuest) Hello(context.Context) error               { return nil }
func (g *testGuest) SetClock(context.Context, time.Time) error { return nil }
func (g *testGuest) Health(context.Context) (workloads.GuestHealth, error) {
	return workloads.GuestHealth{Uptime: time.Second, ContainerdReady: true}, nil
}

func (g *testGuest) Shutdown(context.Context, time.Duration) ([]string, error) {
	return []string{"workspace"}, nil
}

func (g *testGuest) CreateContainer(
	_ context.Context,
	create workloads.GuestContainer,
) (workloads.GuestSecurity, error) {
	g.created <- create

	return create.Security, nil
}

func (g *testGuest) StartContainer(context.Context, workloads.GuestStart) (bool, error) {
	g.started <- struct{}{}

	return true, nil
}

func (g *testGuest) SignalContainer(
	context.Context,
	string,
	workloads.GuestSignal,
) error {
	return nil
}

func (g *testGuest) ContainerExit(context.Context, string) (workloads.GuestExitWaiter, error) {
	return func(ctx context.Context) (workloads.GuestContainerExit, error) {
		select {
		case <-g.exited:
			return workloads.GuestContainerExit{
				Reason: "exited", Code: new(7), Started: time.Now(), Finished: time.Now(),
			}, nil
		case <-ctx.Done():
			return workloads.GuestContainerExit{}, fmt.Errorf(
				"wait for test exit: %w",
				context.Cause(ctx),
			)
		}
	}, nil
}

func (g *testGuest) NextConnection(ctx context.Context) (workloads.GuestConnection, error) {
	select {
	case connection := <-g.connections:
		g.accepted <- connection

		return workloads.GuestConnection{ID: "c1", Name: connection.host, Port: 443}, nil
	case <-ctx.Done():
		return workloads.GuestConnection{}, fmt.Errorf(
			"wait for test connection: %w",
			context.Cause(ctx),
		)
	}
}

func (g *testGuest) Connection(ctx context.Context, _ string) (workloads.GuestLink, error) {
	select {
	case connection := <-g.accepted:
		g.accepted <- connection

		return workloads.GuestLink{
			Sent: connection.guest, Received: connection.guest, Done: ctx.Done(),
		}, nil
	case <-ctx.Done():
		return workloads.GuestLink{}, fmt.Errorf("open the test connection: %w", context.Cause(ctx))
	}
}

func (g *testGuest) CloseConnection(_ string) {
	select {
	case connection := <-g.accepted:
		_ = connection.guest.Close()
	default:
	}
}

type testConnection struct {
	host  string
	guest net.Conn
}

func (fixture *world) request(ctx context.Context, authority, host string) (int, string) {
	fixture.t.Helper()

	program, peer := net.Pipe()
	defer func() { _ = program.Close() }()
	defer func() { _ = peer.Close() }()

	select {
	case fixture.guest.connections <- &testConnection{host: host, guest: peer}:
	case <-ctx.Done():
		fixture.t.Fatal(ctx.Err())
	}

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(authority)) {
		fixture.t.Fatal("invalid workload authority")
	}

	config := new(tls.Config)
	config.RootCAs, config.ServerName, config.MinVersion = roots, host, tls.VersionTLS13

	conn := tls.Client(program, config)

	err := conn.HandshakeContext(ctx)
	if err != nil {
		fixture.t.Fatal(err)
	}

	return fixture.requestSite(ctx, conn, host)
}

func (fixture *world) requestSite(
	ctx context.Context, conn net.Conn, host string,
) (int, string) {
	fixture.t.Helper()

	deadline, _ := ctx.Deadline()

	err := conn.SetDeadline(deadline)
	if err != nil {
		fixture.t.Fatal(err)
	}

	_, err = fmt.Fprintf(
		conn,
		"GET /private HTTP/1.1\r\nHost: %s\r\nAuthorization: Bearer placeholder\r\nConnection: close\r\n\r\n",
		host,
	)
	if err != nil {
		fixture.t.Fatal(err)
	}

	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		"https://"+host+"/private",
		nil,
	)
	if err != nil {
		fixture.t.Fatal(err)
	}

	response, err := http.ReadResponse(bufio.NewReader(conn), request)
	if err != nil || response == nil {
		fixture.t.Fatal(err)

		return 0, ""
	}

	defer func() { _ = response.Body.Close() }()

	data, err := io.ReadAll(response.Body)
	if err != nil {
		fixture.t.Fatal(err)
	}

	return response.StatusCode, string(data)
}

func realProxy(t *testing.T, _ string) string {
	t.Helper()

	path, err := filepath.Abs(filepath.Join(os.Getenv("TEST_SRCDIR"), os.Getenv("TEST_WORKSPACE"),
		os.Getenv("AFAKT_PROXY_TEST_BINARY")))
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func fixtureProxy(t *testing.T, dir string) string {
	t.Helper()

	server := httptest.NewUnstartedServer(
		http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			if request.URL.Path != "/private" ||
				request.Header.Get("Authorization") != "Bearer "+testToken {
				writer.WriteHeader(http.StatusForbidden)

				return
			}

			_, _ = io.WriteString(writer, "authorized\n")
		}),
	)
	server.TLS = new(tls.Config)
	server.TLS.MinVersion, server.TLS.Certificates = tls.VersionTLS12, []tls.Certificate{
		certificate(t, "api.github.com", x509.ExtKeyUsageServerAuth),
	}
	server.StartTLS()
	t.Cleanup(server.Close)

	ca := pem.EncodeToMemory(
		&pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: server.Certificate().Raw},
	)
	for name, data := range map[string][]byte{
		"github.pem": ca, "github.addr": []byte(server.Listener.Addr().String()),
	} {
		err := os.WriteFile(filepath.Join(dir, name), data, 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, proxyFixture)

	err = os.Symlink(self, path)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

// inherited takes the supervisor's two connections. A stand-in that gives them to the module isn't shut in, so it can
// dial a site on loopback.
func inherited() (net.Conn, net.Conn, error) {
	guest, guestErr := sockets.Inherited(handover.GuestDescriptor, "guest")
	control, controlErr := sockets.Inherited(handover.ControlDescriptor, "supervisor")

	return guest, control, errors.Join(guestErr, controlErr)
}

func githubProxy() error {
	dir, err := os.OpenRoot(filepath.Dir(os.Args[0]))
	if err != nil {
		return fmt.Errorf("open the proxy fixture directory: %w", err)
	}

	defer func() { _ = dir.Close() }()

	address, err := dir.ReadFile("github.addr")
	if err != nil {
		return err
	}

	certificate, err := dir.ReadFile("github.pem")
	if err != nil {
		return err
	}

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(certificate) {
		return errFixtureCA
	}

	guest, control, err := inherited()
	if err != nil {
		return err
	}

	proxy, err := afaktworkloadproxy.New(afaktworkloadproxy.Deps{
		Handover: os.Stdin,
		Log:      slog.Default(),
		Guest:    guest,
		Control:  control,
		Outside:  fixtureDialer{address: string(address)},
		Roots:    roots,
	})
	if err != nil {
		return err
	}

	id, profile, server := proxy.Workload()

	model, err := modelproxy.New(modelproxy.Deps{
		Log: slog.Default(), WorkloadID: id, Profile: profile, Server: server, Hosts: proxy.Hosts(),
	})
	if err != nil {
		return err
	}

	proxy.RegisterModels(model)

	orders, err := workloadproxyapi.New(workloadproxyapi.Deps{Containers: proxy.Containers()})
	if err != nil {
		return err
	}

	mux := http.NewServeMux()
	orders.RegisterHTTP(mux)
	proxy.RegisterSupervisor(mux)

	return proxy.Run(context.Background())
}

type fixtureDialer struct{ address string }

// Dial is as [connections.Dialer] says.
func (d fixtureDialer) Dial(
	ctx context.Context,
	name string,
	port uint16,
) (interface {
	net.Conn
	CloseWrite() error
}, error,
) {
	if name != "api.github.com" || port != 443 {
		return nil, errFixtureSite
	}

	conn, err := new(net.Dialer).DialContext(ctx, "tcp", d.address)
	if err != nil {
		return nil, fmt.Errorf("dial the test site: %w", err)
	}

	if tcp, ok := conn.(*net.TCPConn); ok {
		return tcp, nil
	}

	_ = conn.Close()

	return nil, errFixtureConnection
}

func certificate(t *testing.T, name string, usage x509.ExtKeyUsage) tls.Certificate {
	t.Helper()

	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	cert := new(x509.Certificate)
	cert.SerialNumber = big.NewInt(1)
	cert.NotBefore, cert.NotAfter = time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	cert.IsCA, cert.BasicConstraintsValid = true, true
	cert.KeyUsage, cert.ExtKeyUsage = x509.KeyUsageDigitalSignature|x509.KeyUsageCertSign, []x509.ExtKeyUsage{
		usage,
	}
	cert.DNSNames = []string{name}

	der, err := x509.CreateCertificate(rand.Reader, cert, cert, public, key)
	if err != nil {
		t.Fatal(err)
	}

	var identity tls.Certificate

	identity.Certificate, identity.PrivateKey = [][]byte{der}, key

	return identity
}

func (fixture *world) noSecretInProcess(pid int) {
	fixture.t.Helper()

	processes, err := os.OpenRoot("/proc")
	if errors.Is(err, fs.ErrNotExist) {
		return // This system does not expose process arguments through procfs.
	}

	if err != nil {
		fixture.t.Fatal(err)
	}

	defer func() { _ = processes.Close() }()

	for _, process := range []int{pid, os.Getpid()} {
		for _, name := range []string{"cmdline", "environ"} {
			data, err := processes.ReadFile(filepath.Join(strconv.Itoa(process), name))
			if err != nil || leaks(data) {
				fixture.t.Fatalf(
					"could not verify token absence from %s of a running process",
					name,
				)
			}
		}
	}
}

func (fixture *world) noSecretInFiles() {
	fixture.t.Helper()

	files, err := os.OpenRoot(fixture.dir)
	if err != nil {
		fixture.t.Fatal(err)
	}

	defer func() { _ = files.Close() }()

	err = fs.WalkDir(files.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}

		data, err := files.ReadFile(path)
		if leaks(data) {
			return errFixtureSecret
		}

		return err
	})
	if err != nil {
		fixture.t.Fatal(err)
	}
}

func leaks(data []byte) bool {
	return bytes.Contains(data, []byte(testToken)) ||
		bytes.Contains(data, []byte(base64.StdEncoding.EncodeToString([]byte(testToken))))
}

// receive returns what comes next on from.
func receive[T any](ctx context.Context, t *testing.T, from <-chan T) *T {
	t.Helper()

	select {
	case value := <-from:
		return &value
	case <-ctx.Done():
		t.Fatal(ctx.Err())

		return nil
	}
}
