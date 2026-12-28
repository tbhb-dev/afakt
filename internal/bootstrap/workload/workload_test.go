// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/adapter/supervisor/supervisortest"
	app "go.tbhb.dev/afakt/internal/app/supervisor"
	"go.tbhb.dev/afakt/internal/bootstrap/workload"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	"go.tbhb.dev/afakt/internal/support/faults"
)

const (
	refused     = "503 server-unavailable"
	refusedDial = "the host refuses this connection"
	socketName  = "link.sock"
	unixSocket  = "unix"
)

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// listen opens link.sock in a private folder.
func listen(t *testing.T) (*net.UnixListener, string) {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "afakt-") //nolint:usetesting // Short socket path.
	requireOK(t, err)

	path := filepath.Join(dir, socketName)
	listener, err := net.ListenUnix(unixSocket, &net.UnixAddr{Name: path, Net: unixSocket})
	requireOK(t, err)
	t.Cleanup(func() { _ = errors.Join(listener.Close(), os.RemoveAll(dir)) })

	return listener, path
}

// serve runs a fake server that answers with the workload, the profile and the
// first line of the message. The function cuts the connection of the first request,
// and returns once the client has noticed.
func serve(t *testing.T) (string, func()) {
	t.Helper()

	listener, path := listen(t)
	opened, closed := make(chan net.Conn, 1), make(chan struct{})

	var (
		protocols http.Protocols
		first     sync.Once
	)

	protocols.SetUnencryptedHTTP2(true)

	//nolint:exhaustruct_v5,gosec // The test ends each connection.
	server := &http.Server{
		Protocols: &protocols,
		ConnState: func(conn net.Conn, state http.ConnState) {
			switch state { //nolint:exhaustive // The others say nothing about the cut.
			case http.StateNew:
				first.Do(func() { opened <- conn })
			case http.StateClosed:
				select {
				case closed <- struct{}{}:
				case <-t.Context().Done():
				}
			}
		},
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			message, _ := io.ReadAll(request.Body)
			line, _, _ := strings.Cut(string(message), "\r\n")
			_, _ = fmt.Fprintf(writer, "%s %s %s", request.Header.Get("Afakt-Workload-Id"),
				request.Header.Get("Afakt-Profile"), line)
		}),
	}

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(func() { _ = server.Close() })

	return path, func() {
		conn, ok := (<-opened).(*net.UnixConn)
		if !ok {
			t.Fatal("the server has no Unix socket")

			return // For the nil analyzer.
		}

		// The client closes its end when it sees this one closed, and dials anew
		// for the next request.
		requireOK(t, conn.CloseWrite())
		<-closed
	}
}

// agent runs the proxy, and returns what sends a request as a program in the
// workload does. The answer is its status, the proxy's own error, and the body.
func agent(t *testing.T, proxy *llmproxy.Proxy, certificate []byte) func(target string) string {
	t.Helper()

	roots, done := x509.NewCertPool(), make(chan struct{})
	if !roots.AppendCertsFromPEM(certificate) {
		t.Fatalf("no certificate: %q", certificate)
	}

	go func() {
		defer close(done)

		proxy.Run(t.Context())
	}()

	t.Cleanup(func() { <-done })

	//nolint:exhaustruct_v5 // Go's defaults for the rest.
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13},
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			dialer := app.NewModelDialer(slog.New(slog.DiscardHandler), proxy, nil)

			return dialer.Dial(ctx, network.ModelName, 443)
		},
	}

	return func(target string) string {
		t.Helper()

		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
			"https://"+network.ModelName+target, nil)
		requireOK(t, err)

		response, err := transport.RoundTrip(request)
		if err != nil {
			return err.Error()
		}

		defer func() { _ = response.Body.Close() }()

		code := response.Header.Get("Afakt-Llm-Gateway-Error")
		if code != "" {
			return fmt.Sprint(response.StatusCode, " ", code)
		}

		body, _ := io.ReadAll(response.Body)

		return fmt.Sprintf("%d %s", response.StatusCode, body)
	}
}

// Each new connection gets the checks again, and the proxy recovers by itself.
func TestModelProxy(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	path, cut := serve(t)
	folder := filepath.Dir(path)
	log := slog.New(slog.NewTextHandler(&logs, nil))
	proxy, certificate, err := llmproxy.Open(
		llmlink.NewLocal(log, path, "workload-1", "claude-code:try"),
	)
	requireOK(t, err)

	ask := agent(t, proxy, certificate)
	check := func(target, want string) {
		t.Helper()

		if got := ask(target); got != want {
			t.Errorf("%s: got %q, want %q", target, got, want)
		}
	}

	const answer = "200 workload-1 claude-code:try GET "

	check("/one", answer+"/one HTTP/1.1")
	cut()
	requireOK(t, os.Chmod(folder, 0o755)) //nolint:gosec // The proxy has to refuse it.
	check("/open", refused)
	check("/open", refused)
	requireOK(t, os.Chmod(folder, 0o700)) //nolint:gosec // A folder needs the search bit.
	check("/two", answer+"/two HTTP/1.1")

	const reason = "the folder of link.sock isn't this user's own with mode 0700"
	if strings.Count(logs.String(), reason+"\"\n") != 1 ||
		strings.Count(logs.String(), "\n") != 1 {
		t.Errorf("got the log %q, want one line with %q", &logs, reason)
	}
}

// TestFrozenUpload uses a real clock because a writer holding the HTTP/2
// connection's mutex keeps synctest's clock from advancing.
func TestFrozenUpload(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()

	log, file, err := supervisor.NewModelLog(filepath.Join(folder, "model.log"))
	if err != nil {
		t.Errorf("make the log: %v", err)

		return
	}

	link := llmlink.New(func(context.Context) (net.Conn, error) {
		client, peer := net.Pipe()

		t.Cleanup(func() { _ = peer.Close() })

		// Fill a small buffer, then stop reading and keep the connection open.
		go func() { _, _ = io.CopyN(io.Discard, peer, 8<<10) }()

		return client, nil
	}, "workload", "claude-code:one", llmlink.Timeout(faults.LogReporter{Log: log}))

	const streams = 16

	body := "private-model-input" + strings.Repeat("x", 400<<10-len("private-model-input"))

	var requests sync.WaitGroup

	for range streams {
		requests.Go(func() { frozenUpload(t, link, body) })
	}

	requests.Wait()
	requireOK(t, file.Close())

	logs, err := fs.ReadFile(os.DirFS(folder), "model.log")
	requireOK(t, err)

	got := bytes.Count(logs, []byte("fault=server-hangs"))
	if got != streams || bytes.Contains(logs, []byte("private-model-input")) {
		t.Errorf("%d uploads produced %d hang reports, log %q", streams, got, logs)
	}
}

func frozenUpload(t *testing.T, link *llmlink.Client, body string) {
	t.Helper()

	harness, supervisor := net.Pipe()
	defer func() { _ = harness.Close() }()

	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()

	go llmproxy.Serve(ctx, supervisor, link)

	go func() {
		_, _ = fmt.Fprintf(harness, "POST /v1/messages HTTP/1.1\r\nHost: %s\r\n"+
			"Content-Length: %d\r\n\r\n%s", network.ModelName, len(body), body)
	}()

	answer, err := http.ReadResponse(bufio.NewReader(harness), nil)
	if err != nil || answer == nil || answer.Body == nil {
		t.Error(err)

		return
	}

	_, err = io.Copy(io.Discard, answer.Body)
	err = errors.Join(err, answer.Body.Close())

	if err != nil || answer.StatusCode != http.StatusGatewayTimeout ||
		answer.Header.Get("Afakt-Llm-Gateway-Error") != "server-hung" || !answer.Close {
		t.Errorf("frozen upload: %s, headers %v, body error %v", answer.Status, answer.Header, err)
	}
}

func TestConnectModelInvalidProfile(t *testing.T) {
	t.Parallel()

	logPath := filepath.Join(t.TempDir(), "model.log")

	var config supervisor.Config

	//nolint:exhaustruct_v5 // Only Profile and Log matter before the error.
	model := vmprovider.Model{Profile: "invalid", Log: logPath}

	stop, err := workload.ConnectModel("workload-1", model, &config)
	if stop != nil || !errors.Is(err, llmprofile.ErrInvalidRef) {
		t.Fatalf("got stop=%t, err=%v, want ErrInvalidRef", stop != nil, err)
	}

	_, statErr := os.Stat(logPath)
	if !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("log file exists or unexpected error: %v", statErr)
	}
}

// countingDialer counts its dials, and refuses each.
type countingDialer struct{ dials *atomic.Int32 }

func (d countingDialer) Dial(context.Context, string, uint16) (interface {
	net.Conn
	CloseWrite() error
}, error,
) {
	d.dials.Add(1)

	return nil, net.ErrClosed
}

func TestAgyTokenProxy(t *testing.T) {
	t.Parallel()

	listener, path := listen(t)

	var serverCalls, outsideCalls atomic.Int32

	go func() {
		for conn, err := listener.Accept(); err == nil; conn, err = listener.Accept() {
			serverCalls.Add(1)

			_ = conn.Close()
		}
	}()

	configure := func(profile string) *supervisor.Config {
		var cfg supervisor.Config

		cfg.Dial = countingDialer{&outsideCalls}

		model := vmprovider.Model{
			Profile: profile,
			Socket:  path,
			Log:     filepath.Join(t.TempDir(), "model.log"),
		}
		stop, err := workload.ConnectModel(profile, model, &cfg)
		requireOK(t, err)
		t.Cleanup(stop)

		return &cfg
	}

	agy := configure("agy:try")
	checkAgyRequests(t, agy)

	if serverCalls.Load() != 0 || outsideCalls.Load() != 0 {
		t.Fatalf("agy token host dialed the public network (%d) or model socket (%d)",
			outsideCalls.Load(), serverCalls.Load())
	}

	claude := configure("claude-code:try")

	_, err := claude.Dial.Dial(t.Context(), network.AgyOAuthHost, 443)
	if err == nil || err.Error() != refusedDial || outsideCalls.Load() != 1 ||
		serverCalls.Load() != 0 {
		t.Fatalf(
			"Claude token host dial: %v, public=%d, socket=%d",
			err,
			outsideCalls.Load(),
			serverCalls.Load(),
		)
	}
}

func checkAgyRequests(t *testing.T, cfg *supervisor.Config) {
	t.Helper()

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(*cfg.Create.CaCertificate)) {
		t.Fatal("invalid workload CA")
	}

	var config tls.Config

	config.RootCAs, config.MinVersion = roots, tls.VersionTLS13

	var transport http.Transport

	transport.TLSClientConfig = &config
	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return cfg.Dial.Dial(ctx, network.AgyOAuthHost, 443)
	}

	t.Cleanup(transport.CloseIdleConnections)

	for _, test := range []struct {
		method, path, host, code, body string
		status                         int
	}{
		{http.MethodPost, "/token", "", "", `{"access_token":"placeholder","expires_in":3600,"token_type":"Bearer"}`, 200},
		{http.MethodGet, "/tokeninfo", "", "route-not-allowed", "", 404},
		{http.MethodPost, "/token", network.ModelName, "ambiguous-authority", "", 400},
	} {
		req, err := http.NewRequestWithContext(
			t.Context(),
			test.method,
			"https://"+network.AgyOAuthHost+test.path,
			strings.NewReader("grant_type=refresh_token"),
		)
		if err != nil || req == nil {
			t.Fatal(err)

			return
		}

		if test.host != "" {
			req.Host = test.host
		}

		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		status, code, body := readTokenReply(t, &transport, req)
		if status != test.status || code != test.code || (test.body != "" && body != test.body) {
			t.Fatalf("%s %s: %d %s %q", test.method, test.path, status, code, body)
		}

		t.Logf("%s %s: %d %s %s", test.method, test.path, status, code, body)
	}
}

func readTokenReply(
	t *testing.T,
	transport *http.Transport,
	req *http.Request,
) (int, string, string) {
	t.Helper()

	resp, err := transport.RoundTrip(req)
	if err != nil || resp == nil || resp.Body == nil {
		t.Fatal(err)

		return 0, "", ""
	}

	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	requireOK(t, err)

	return resp.StatusCode, resp.Header.Get("Afakt-Llm-Gateway-Error"), string(body)
}

// refusedDial is all that a guest's connection hears about a refusal.
func TestLocalEgress(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var config supervisor.Config

		workload.ConnectPublic(&config)

		denied := rapid.SampledFrom([]string{"::ffff:10.0.0.1", "100.127.0.1"}).Draw(run, "denied")
		conn, err := config.Dial.Dial(t.Context(), denied, 443)

		if conn != nil || !errors.Is(err, network.ErrDenied) {
			run.Fatalf("%s: got %v, %v", denied, conn, err)
		}
	})
}

// The guest connection finds the proxy's own write limit on the connection, and a
// plain nil when the proxy refuses.
func TestTunnelWriteLimitSurvivesConversion(t *testing.T) {
	t.Parallel()

	var config supervisor.Config

	attachTestModel(t, true, &config)

	conn, err := config.Dial.Dial(t.Context(), network.ModelName, 443)
	requireOK(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	limit, ok := conn.(guestconn.WriteTimeout)
	if !ok || limit.WriteTimeout() != 5*time.Minute {
		t.Errorf("a %T has no limit of 5 minutes", conn)
	}

	refused, err := config.Dial.Dial(t.Context(), network.ModelName, 80)
	if refused != nil || err == nil {
		t.Errorf("port 80: got %v, %v", refused, err)
	}
}

// A flood of refused dials leaves all 16 places of the proxy to the model, and a
// closed connection gives its place back.
func TestDialPlaces(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var config supervisor.Config

		attachTestModel(t, true, &config)

		for range 1000 {
			go func() { _, _ = config.Dial.Dial(t.Context(), "other.example", 443) }()
		}

		var (
			last interface{ Close() error }
			err  error
		)

		for range 16 {
			last, err = config.Dial.Dial(t.Context(), network.ModelName, 443)
			requireOK(t, err)
		}

		conn, err := config.Dial.Dial(t.Context(), network.ModelName, 443)
		if conn != nil || err == nil || err.Error() != refusedDial {
			t.Errorf("the 17th: %v, %v", conn, err)
		}

		requireOK(t, last.Close())
		synctest.Wait()

		_, err = config.Dial.Dial(t.Context(), network.ModelName, 443)
		requireOK(t, err)
	})
}

// TestRefusedAtOnce swaps slog.Default(), so it can't run in parallel with
// TestLocalEgress.
//
//nolint:paralleltest // Swaps slog.Default(), which TestLocalEgress logs to in parallel.
func TestRefusedAtOnce(t *testing.T) {
	var buf bytes.Buffer

	old := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	for _, withProfile := range []bool{false, true} {
		var config supervisor.Config

		workload.ConnectPublic(&config)

		modelPath := attachTestModel(t, withProfile, &config)

		for _, target := range []struct {
			name string
			port uint16
			rule string
		}{
			{"10.0.0.1", 22, "private address"},
			{"api.afakt.internal", 443, "internal name"},
		} {
			buf.Reset()

			var (
				dialErr error
				elapsed time.Duration
			)

			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				conn, err := config.Dial.Dial(t.Context(), target.name, target.port)
				elapsed = time.Since(start)
				dialErr = err

				if conn != nil {
					t.Errorf("profile=%t %s:%d connected", withProfile, target.name, target.port)
				}
			})

			checkDialRefusal(t, withProfile, target.name, target.port, target.rule,
				elapsed, dialErr, buf.String(), modelPath)
		}
	}
}

func attachTestModel(t *testing.T, withProfile bool, config *supervisor.Config) string {
	t.Helper()

	if !withProfile {
		return ""
	}

	dir := t.TempDir()
	modelPath := filepath.Join(dir, "model.log")
	model := vmprovider.Model{
		Profile: "claude-code:try",
		Socket:  filepath.Join(dir, "none.sock"),
		Log:     modelPath,
	}

	stop, err := workload.ConnectModel("workload-1", model, config)
	requireOK(t, err)
	t.Cleanup(stop)

	return modelPath
}

func checkDialRefusal(
	t *testing.T,
	withProfile bool,
	name string,
	port uint16,
	rule string,
	elapsed time.Duration,
	dialErr error,
	line, modelPath string,
) {
	t.Helper()

	if elapsed != 0 {
		t.Errorf("profile=%t %s:%d waited %s", withProfile, name, port, elapsed)
	}

	if withProfile {
		checkProfileRefusal(t, name, port, dialErr, modelPath)
	} else if !errors.Is(dialErr, network.ErrDenied) {
		t.Errorf("profile=false %s:%d got %v, want ErrDenied", name, port, dialErr)
	}

	want := fmt.Sprintf(
		"msg=\"refused a connection of the guest\" name=%s port=%d protocol=tcp rule=%q",
		name,
		port,
		rule,
	)
	if !strings.Contains(line, want) {
		t.Errorf("profile=%t: got the log %q, want %q", withProfile, line, want)
	}
}

func checkProfileRefusal(t *testing.T, name string, port uint16, dialErr error, modelPath string) {
	t.Helper()

	if dialErr == nil || dialErr.Error() != refusedDial ||
		errors.Is(dialErr, network.ErrDenied) {
		t.Errorf("profile=true %s:%d got %v, want the fixed refusal", name, port, dialErr)
	}

	data, err := os.ReadFile(modelPath) //nolint:gosec // Test temp file.
	if err != nil || strings.Contains(string(data), name) {
		t.Errorf("model log for %s:%d: %q, %v", name, port, data, err)
	}
}

func TestTwoWorkloadsAllowed(t *testing.T) {
	t.Parallel()

	first := netip.MustParseAddrPort("10.254.254.1:5432")
	second := netip.MustParseAddrPort("10.254.254.2:6379")

	var cfgA, cfgB supervisor.Config

	workload.ConnectPublic(&cfgA, first)
	workload.ConnectPublic(&cfgB, second)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// Each workload's own exception passes policy, and the other's is denied.
	// How an allowed connect ends depends on the system, so only ErrDenied counts.
	for _, test := range []struct {
		name   string
		cfg    supervisor.Config
		target netip.AddrPort
		denied bool
	}{
		{"A own", cfgA, first, false},
		{"A other", cfgA, second, true},
		{"B own", cfgB, second, false},
		{"B other", cfgB, first, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := test.cfg.Dial.Dial(ctx, test.target.Addr().String(), test.target.Port())
			if errors.Is(err, network.ErrDenied) != test.denied {
				t.Errorf("%s: got %v, want denied=%t", test.name, err, test.denied)
			}
		})
	}
}

// modelServer answers on a link.sock with what the supervisor says about the workload.
// It then waits until the supervisor ends the request, and closes ended.
func modelServer(t *testing.T, ended chan struct{}) string {
	t.Helper()

	listener, path := listen(t)

	answer := func(writer http.ResponseWriter, request *http.Request) {
		//nolint:gosec // No browser reads it.
		_, _ = fmt.Fprintln(writer,
			request.Header["Afakt-Workload-Id"], request.Header["Afakt-Profile"])
		_ = http.NewResponseController(writer).Flush()

		<-request.Context().Done()
		close(ended)
	}

	server := httptest.NewUnstartedServer(http.HandlerFunc(answer))
	server.Listener = listener
	server.Config.Protocols = new(http.Protocols)
	server.Config.Protocols.SetUnencryptedHTTP2(true)
	server.Start()
	t.Cleanup(server.Close)

	return path
}

// refuses checks that each target gets a status without the host's reason.
func refuses(t *testing.T, session *hostconn.Session) {
	t.Helper()

	for _, target := range []struct {
		name string
		port uint16
	}{
		{"llm.afakt.internal", 80},
		{"api.afakt.internal", 443},
		{"api.anthropic.com", 443},
		{"router", 443},
		{"wpad", 80},
		{"localhost", 443},
		{"nas.local", 445},
		{"127.0.0.1", 443},
		{"0x7f.1", 443},
		{"2130706433", 443},
		{"10.0.0.1", 22},
		{"169.254.169.254", 80},
		{"::1", 443},
		{"::ffff:10.0.0.1", 443},
		{"64:ff9b::a00:1", 443},
		{"missing.example", 443},
	} {
		_, err := session.Dial(t.Context(), target.name, target.port)
		refusal, ok := errors.AsType[*hostconn.TunnelError](err)

		if !ok || refusal.StatusCode != http.StatusBadGateway {
			t.Errorf("%v: %v", target, err)
		}
	}
}

// askModel names another workload and profile in a request to the model, and reads until
// the answer has the right ones.
func askModel(t *testing.T, session *hostconn.Session, certificate string) error {
	t.Helper()

	tunnel, err := session.Dial(t.Context(), "llm.afakt.internal", 443)
	if err != nil || tunnel == nil {
		return errors.Join(err)
	}

	config := new(tls.Config)
	config.ServerName, config.RootCAs = "llm.afakt.internal", x509.NewCertPool()
	config.MinVersion = tls.VersionTLS13
	config.RootCAs.AppendCertsFromPEM([]byte(certificate))

	conn := tls.Client(tunnel, config)
	_, err = io.WriteString(conn, "GET / HTTP/1.1\r\nHost: llm.afakt.internal\r\n"+
		"Afakt-Workload-Id: other\r\nAfakt-Profile: claude-code:other\r\n\r\n")

	answer, text := make([]byte, 1000), ""
	for err == nil && !strings.Contains(text, "[workload-1] [claude-code:try]\n") {
		var count int

		count, err = conn.Read(answer)
		text += string(answer[:count])
	}

	return errors.Join(err)
}

var errMissingAddress = errors.New("test resolver found no address")

type missingResolver struct{}

func (missingResolver) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return nil, errMissingAddress
}

func publicStandIn(t *testing.T) supervisortest.DialFunc {
	t.Helper()

	near, far := net.Pipe()

	t.Cleanup(func() { _, _ = near.Close(), far.Close() })

	go func() { _, _ = io.Copy(far, far) }()

	config := egress.Config{Policy: nil, Resolver: missingResolver{}, Timeout: 0}
	missing := egress.New(config)

	return func(ctx context.Context, name string, port uint16) (guestconn.Conn, error) {
		switch {
		case name == "public.example" && port == 8443:
			return supervisortest.Upstream{Conn: near}, nil
		case name == "missing.example":
			_, err := missing.Dial(ctx, name, port)

			return nil, err //nolint:wrapcheck // This pretends to be the public dialer.
		default:
			return nil, net.ErrClosed
		}
	}
}

func checkPublicEcho(t *testing.T, session *hostconn.Session) {
	t.Helper()

	public, err := session.Dial(t.Context(), "public.example", 8443)
	if err != nil || public == nil {
		panic(err)
	}
	defer func() { _ = public.Close() }()

	_ = public.SetDeadline(time.Now().Add(5 * time.Second))

	_, sent := io.WriteString(public, "ok")
	data := make([]byte, 2)
	_, received := io.ReadFull(public, data)

	if sent != nil || received != nil || string(data) != "ok" {
		t.Errorf("public echo %q: %v, %v", data, sent, received)
	}
}

// TestModelOnly checks that the model route stays bound to the workload and
// profile while a public tunnel can also carry traffic.
func TestModelOnly(t *testing.T) {
	t.Parallel()

	machine, ended := supervisortest.New(t), make(chan struct{})
	machine.Config.Dial = publicStandIn(t)
	log := filepath.Join(t.TempDir(), "model.log")

	model := vmprovider.Model{
		Profile: "claude-code:try", Socket: modelServer(t, ended), Log: log,
	}

	end, err := workload.ConnectModel("workload-1", model, &machine.Config)
	if err != nil || end == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	_, session := machine.Connect(t)

	refuses(t, session)
	checkPublicEcho(t, session)

	err = askModel(t, session, *machine.Config.Create.CaCertificate)

	end()

	if err == nil {
		<-ended
	}

	late, _ := machine.Config.Dial.Dial(t.Context(), "llm.afakt.internal", 443)

	// Without a log of its own, the workload doesn't start.
	_, taken := workload.ConnectModel("workload-2", model, &machine.Config)
	lines, readErr := os.ReadFile(log) //nolint:gosec // The test's own file.

	if err != nil || readErr != nil || late != nil || !errors.Is(taken, os.ErrExist) ||
		strings.Count(string(lines), "refused") != 16 {
		t.Errorf("%v, %v, a connection after the end: %v, a second log: %v, and the log:\n%s",
			err, readErr, late, taken, lines)
	}
}
