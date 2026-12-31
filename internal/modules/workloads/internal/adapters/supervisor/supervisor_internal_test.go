// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	guestapi "go.tbhb.dev/afakt/internal/httpapi/guest"
	workloadproxyapi "go.tbhb.dev/afakt/internal/httpapi/workloadproxy"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/bootfiles"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi/workloadapitest"
	"go.tbhb.dev/afakt/internal/platform/egress"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
	workloadsdk "go.tbhb.dev/afakt/sdk/go/workload"
)

const (
	testToken          = "test-token-which-must-stay-out-of-the-guest"
	proxyFixture       = "proxy-test-github"
	testLimit          = 10 * time.Second
	testProfile        = "claude-code:main"
	fixtureRenewalPath = "/v1/token"
	fixtureValuesPath  = "/v1/workload-instances/instance-1/credentials"
	fixtureLLMPath     = "/v1/llm/requests"
	fixtureGitHubHost  = "api.github.com"
	fixtureShellPath   = "/bin/sh"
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
	case restartFixture:
		run = runRestartSupervisor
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
		{"GitHub with a test dialer in the proxy subprocess", fixtureGitHubHost, fixtureProxy},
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
	// Without a model account, there's no link.sock, and the proxy takes that.
	instance.Receipt.LLMProfile, instance.ServerSocket = "", ""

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
}

func verifySupervision(t *testing.T, host string, proxy func(*testing.T, string) string) {
	t.Helper()

	ctx, fixture := newWorld(t, proxy)
	instance := fixture.instance(ctx, http.StatusOK)
	exits := make(chan int, 1)
	instance.Exited = func(code int) { exits <- code }
	// A list of its own, so that a write into the boot's shared one would show.
	instance.Create.Env = []string{"FIXTURE=1"}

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

	// An empty workspace takes no call, so an image without it boots too.
	if len(fixture.guest.hydrated) != 0 {
		t.Error("the guest was asked to hydrate an empty workspace")
	}

	verifySidecar(ctx, t, fixture, sessionState, instance.Create)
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

func verifySidecar(
	ctx context.Context,
	t *testing.T,
	fixture *world,
	sessionState *session,
	raw workloads.GuestContainer,
) {
	t.Helper()

	raw.Name = "sidecar"

	err := sessionState.orders.create(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}

	sidecar := receive(ctx, t, fixture.guest.created)
	if sidecar == nil || sidecar.Name != raw.Name {
		t.Fatal("the guest did not create the other container")

		return
	}

	for _, setting := range sidecar.Env {
		if strings.HasPrefix(setting, "GH_TOKEN=") || strings.HasPrefix(setting, "GITHUB_TOKEN=") {
			t.Fatal("the other container received a credential placeholder")
		}
	}

	if leaks(fmt.Append(nil, sidecar)) {
		t.Fatal("the other container received a token")
	}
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
	recorded   chan string // the bodies of the records of a workspace
	dialed     net.Conn    // the guest's end of the connection of the latest instance
	// stray is a connection that says something else before the guest's one. silent is a guest that never connects.
	stray, silent bool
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
			input:       new(testInput),
			connections: make(chan *testConnection),
			accepted:    make(chan *testConnection, 1),
			workspace:   workloads.WorkspaceStatus{Commit: "", Branch: ""},
			refusal:     nil,
			hydrated:    make(chan workloads.GuestHydration, 1),
		},
		recorded: make(chan string, 1),
		host:     bootfiles.Identity{Certificate: host, Guest: guest.Certificate[0]},
		peer:     guestapi.Identity{Certificate: guest, Host: host.Certificate[0]},
		dialed:   nil, stray: false, silent: false,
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

	fixture.serveLink(server)
	fixture.serveGuest(ctx, guest)

	var bundle []byte

	api := workloadapitest.Serve(fixture.t, fixture.workloadAPI(status, &bundle))
	bundle = api.TrustBundle

	return vmprovider.Boot{
		ID:           "wl_1",
		InstanceID:   "instance-1",
		Access:       api,
		Guest:        guest,
		Identity:     fixture.host,
		Create:       containerCreate(),
		Input:        nil,
		AllowPrivate: nil,
		Model:        nil,
		SignedIn:     nil,
		OnAttach:     nil,
		Created:      nil,
		Ran:          nil,
		Exited:       nil,
		Cause:        nil,
		Receipt: workloads.Receipt{
			Control:    0,
			Run:        13,
			ClaimedAt:  time.Time{},
			Deadline:   time.Time{},
			ExpiresAt:  time.Time{},
			Stopped:    false,
			Command:    []string{fixtureShellPath, "-c", "run the claimed command"},
			LLMProfile: testProfile,
			Workspace:  nil,

			StdinContent: nil,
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
		Args:   []string{fixtureShellPath, "-c", "run the claimed command"},
		Security: workloads.GuestSecurity{
			Main: "none",
			Exec: "none",
		},
		WorkingDir: "/workspace",
		Names:      nil, ImageEnv: nil, Env: nil, CACertificate: "",
		Hold: false, TTY: false, Stdin: false,
	}
}

// workloadAPI is the workload API's routes for tokens, credentials, and the workspace,
// which answer only the supervisor's own token.
func (fixture *world) workloadAPI(status int, bundle *[]byte) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case fixtureRenewalPath:
			answerFixtureToken(writer, request, *bundle, tokenOf(1), 300)
		case fixtureValuesPath:
			refuseOrSendCredentials(writer, request, status)
		case "/v1/workload-instances/instance-1/workspace":
			fixture.takeRecord(writer, request)
		case fixtureLLMPath:
			answerModel(writer, request)
		default:
			writer.WriteHeader(http.StatusNotFound)
		}
	})
}

func answerFixtureToken(
	writer http.ResponseWriter, request *http.Request, bundle []byte, value string, seconds int,
) {
	if request.Method != http.MethodPost ||
		request.Header.Get("Authorization") != "Bearer "+workloadapitest.Token {
		writer.WriteHeader(http.StatusUnauthorized)

		return
	}

	var asked workloadsdk.TokenRequest

	err := json.UnmarshalRead(request.Body, &asked)
	if err != nil || asked.Audiences == nil || len(*asked.Audiences) != 1 {
		writer.WriteHeader(http.StatusBadRequest)

		return
	}

	answer := workloadsdk.TokenAnswer{
		Certificate: nil,
		Tokens: []workloadsdk.IssuedToken{{
			Audience:         (*asked.Audiences)[0],
			Token:            workloadsdk.SignedToken(value),
			ExpiresInSeconds: seconds,
		}},
		TrustBundle: bundle,
	}

	encoded, err := json.Marshal(answer)
	if err != nil {
		writer.WriteHeader(http.StatusInternalServerError)

		return
	}

	writer.Header().Set("Content-Type", "application/json")
	writer.Header().Set("Cache-Control", "no-store")
	_, _ = writer.Write(encoded)
}

// serveLink serves link.sock, which takes nothing from the supervisor or its proxy.
func (fixture *world) serveLink(server net.Listener) {
	fixture.t.Helper()

	var protocols http.Protocols
	protocols.SetUnencryptedHTTP2(true)

	link := new(http.Server)
	link.Protocols = &protocols
	link.Handler = http.NotFoundHandler()

	go func() { _ = link.Serve(server) }()

	fixture.t.Cleanup(func() { _ = link.Close() })
}

func (fixture *world) serveGuest(ctx context.Context, listener net.Listener) {
	fixture.t.Helper()

	dialer := new(net.Dialer)

	if fixture.silent {
		return
	}

	if fixture.stray {
		mustDial(ctx, fixture.t, listener, "stray, not TLS\n")
	}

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

// answerModel answers only a request of the model route that shows a token of the supervisor's and names no workload.
func answerModel(writer http.ResponseWriter, request *http.Request) {
	head := request.Header

	harness, err := http.ReadRequest(bufio.NewReader(request.Body))
	if err != nil || request.Method != http.MethodPost || request.URL.Path != "/v1/llm/requests" ||
		numberOf(
			head.Get("Authorization"),
		) < 1 || head.Get("Afakt-Workload-Id")+head.Get("Afakt-Profile") != "" ||
		head.Get("X-Forwarded-Host") != egress.ModelName {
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
		&pem.Block{Type: certificatePEM, Headers: nil, Bytes: server.Certificate().Raw},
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

	link := serverlink.New(serverlink.Config{Clock: serverlink.SystemClock{}, Log: slog.Default()})

	proxy, err := afaktworkloadproxy.New(afaktworkloadproxy.Deps{
		Handover: os.Stdin,
		Log:      slog.Default(),
		Link:     link,
		Guests:   nil,
		Control:  nil,
		Servers:  nil,
		Outside:  fixtureDialer{address: string(address)},
		Roots:    roots,
	})
	if err != nil {
		return err
	}

	model, err := newStandInModels(proxy.Hosts())
	if err != nil {
		return err
	}

	proxy.RegisterModels(model)

	err = proxy.RegisterSupervisor(serveOrders(link))
	if err != nil {
		return err
	}

	return proxy.Run(context.Background())
}

// serveOrders serves the supervisor's orders on the containers in the guest.
func serveOrders(link *serverlink.Link) func(workloads.GuestContainers) (http.Handler, error) {
	return func(containers workloads.GuestContainers) (http.Handler, error) {
		orders, err := workloadproxyapi.New(
			workloadproxyapi.Deps{Containers: containers, Server: link},
		)
		if err != nil {
			return nil, err
		}

		mux := http.NewServeMux()
		orders.RegisterHTTP(mux)

		return mux, nil
	}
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
