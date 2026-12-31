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
	"go.tbhb.dev/afakt/internal/guestclient"
	guestapi "go.tbhb.dev/afakt/internal/httpapi/guest"
	modelproxy "go.tbhb.dev/afakt/internal/modules/models/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/platform/egress"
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
	case restartFixture:
		run = runRestartSupervisor
	default:
		os.Exit(m.Run())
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

	// An empty workspace takes no call, so an image without it boots too.
	if len(fixture.guest.hydrated) != 0 {
		t.Error("the guest was asked to hydrate an empty workspace")
	}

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

// The guest hydrates the workspace before the container, and the server hears
// what it started with.
func TestSuperviseWithRepository(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	instance := fixture.instance(ctx, http.StatusOK)
	instance.Receipt.Workspace = &workloads.JobWorkspace{Git: &workloads.JobGit{
		Repository: "https://example.test/widgets.git", Ref: "v1", Branch: "agent/fix",
		CreateBranch: true,
	}}
	fixture.guest.workspace = workloads.WorkspaceStatus{
		Commit: strings.Repeat("a", 40), Branch: "agent/fix",
	}

	booted, err := fixture.supervisor.Supervise(ctx, instance)
	if err != nil || booted == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(booted.Close)

	verifyHydration(t, receive(ctx, t, fixture.guest.hydrated), *instance.Receipt.Workspace.Git)
	verifyRecord(t, receive(ctx, t, fixture.recorded), fixture.guest.workspace.Commit)
}

// verifyHydration checks what the guest was asked to put into the workspace.
func verifyHydration(t *testing.T, asked *workloads.GuestHydration, wanted workloads.JobGit) {
	t.Helper()

	if asked == nil || asked.Git == nil || *asked.Git != wanted || asked.UID != 1000 ||
		asked.GID != 1000 || !slices.Contains(asked.Names, egress.ModelName) {
		t.Fatalf("the guest was asked for %+v", asked)
	}
}

// verifyRecord checks what the server heard of the workspace.
func verifyRecord(t *testing.T, recorded *string, commit string) {
	t.Helper()

	if recorded == nil {
		t.Fatal("the server heard of no workspace")

		return
	}

	for _, want := range []string{
		`"commit":"` + commit + `"`, `"branch":"agent/fix"`, `"id":"worker-1"`, `"run":13`,
		`"reservation":31`,
	} {
		if !strings.Contains(*recorded, want) {
			t.Errorf("the record %s lacks %s", *recorded, want)
		}
	}
}

// Safety: a workspace that didn't get its files starts no container.
func TestSuperviseRefusedRepository(t *testing.T) {
	t.Parallel()

	for reason, want := range map[string]string{
		"repository_refused": workloads.RepositoryRefusedReason,
		"ref_not_found":      workloads.RefNotFoundReason,
		"branch_not_found":   workloads.BranchNotFoundReason,
		"commit_not_found":   workloads.CommitNotFoundReason,
		"workspace_full":     workloads.WorkspaceFullReason,
	} {
		t.Run(reason, func(t *testing.T) {
			t.Parallel()

			ctx, fixture := newWorld(t, realProxy)
			instance := fixture.instance(ctx, http.StatusOK)
			instance.Receipt.Workspace = &workloads.JobWorkspace{Git: &workloads.JobGit{
				Repository: "https://example.test/widgets.git", Ref: "", Branch: "",
				CreateBranch: false,
			}}
			fixture.guest.refusal = &workloads.GuestError{
				Kind: workloads.GuestFailedPrecondition, Reason: reason, Err: errFixtureSite,
			}

			booted, err := fixture.supervisor.Supervise(ctx, instance)
			if booted != nil {
				t.Cleanup(booted.Close)
			}

			refused, found := errors.AsType[*workloads.WorkspaceError](err)
			if booted != nil || !found || refused.Reason != want {
				t.Fatalf("Supervise = %v, want the reason %s", err, want)
			}

			if len(fixture.guest.created) != 0 || len(fixture.recorded) != 0 {
				t.Error("a refused workspace got a container or a record")
			}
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
	host       guestclient.Identity
	peer       guestapi.Identity
	recorded   chan string // the bodies of the records of a workspace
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
		host:     guestclient.Identity{Certificate: host, Guest: guest.Certificate[0]},
		peer:     guestapi.Identity{Certificate: guest, Host: host.Certificate[0]},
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
		Input:        nil,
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

			StdinContent: nil,
			Workspace:    nil,
		},
		ServerSocket: server.Addr().String(),
	}
}

func containerCreate() guestclient.ContainerCreate {
	return guestclient.ContainerCreate{
		Name:   "main",
		Disk:   "image",
		Digest: "sha256:" + strings.Repeat("a", 64),
		User:   "1000",
		Args: new(
			[]string{"/bin/sh", "-c", "run the claimed command"},
		),
		CaCertificate: nil,
		Env:           nil,
		Hold:          false,
		ImageEnv:      nil,
		Names:         nil,
		Security: guestclient.Security{
			Exec: guestclient.TaskSecurity{
				Landlock: "none",
			},
			Main: &guestclient.TaskSecurity{Landlock: "none"},
		},
		Stdin:      false,
		Tty:        false,
		WorkingDir: new("/workspace"),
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
		case "/v1/workload-instances/instance-1/workspace":
			body, err := io.ReadAll(request.Body)
			if err != nil || request.Method != http.MethodPost {
				writer.WriteHeader(http.StatusBadRequest)

				return
			}

			fixture.recorded <- string(body)

			writer.WriteHeader(http.StatusNoContent)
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
	exited      chan struct{}
	output      *testOutput
	input       *testInput
	connections chan *testConnection
	accepted    chan *testConnection

	// What the guest answers to workspace.hydrate, and what it was asked.
	workspace workloads.WorkspaceStatus
	refusal   error
	hydrated  chan workloads.GuestHydration
}

func (g *testGuest) Hydrate(
	_ context.Context, request workloads.GuestHydration,
) (workloads.WorkspaceStatus, error) {
	g.hydrated <- request

	return g.workspace, g.refusal
}

func (g *testGuest) Task(context.Context, string, int64) (workloads.GuestTask, error) {
	var process testProcess

	process.exited, process.input = g.exited, g.input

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

	proxy, err := afaktworkloadproxy.New(afaktworkloadproxy.Deps{
		Handover: os.Stdin, Ready: os.Stdout, Log: slog.Default(),
		Guest: nil, Control: nil, Outside: fixtureDialer{address: string(address)}, Roots: roots,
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

	identity, err := newCertificate(name, usage)
	if err != nil {
		t.Fatal(err)
	}

	return identity
}

// newCertificate is [certificate] for a fixture that runs as its own program.
func newCertificate(name string, usage x509.ExtKeyUsage) (tls.Certificate, error) {
	var identity tls.Certificate

	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return identity, fmt.Errorf("make a key: %w", err)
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
		return identity, fmt.Errorf("sign a certificate: %w", err)
	}

	identity.Certificate, identity.PrivateKey = [][]byte{der}, key

	return identity, nil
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
