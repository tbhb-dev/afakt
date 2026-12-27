// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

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
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	app "go.tbhb.dev/afakt/internal/app/supervisor"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/support/faults"
)

const (
	refused    = "503 server-unavailable"
	socketName = "link.sock"
	unixSocket = "unix"
)

var errUnknown = errors.New("the system can't say")

type connKey struct{}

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

// leaveSocket makes a socket at path that nobody listens on.
func leaveSocket(t *testing.T, path string) {
	t.Helper()

	left, err := net.ListenUnix(unixSocket, &net.UnixAddr{Name: path, Net: unixSocket})
	requireOK(t, err)
	left.SetUnlinkOnClose(false)
	requireOK(t, left.Close())
}

// serve runs a fake server that answers with the workload, the profile and the
// first line of the message. For /cut, it breaks off the connection after that.
func serve(t *testing.T) string {
	t.Helper()

	listener, path := listen(t)

	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	//nolint:exhaustruct_v5,gosec // The test ends each connection.
	server := &http.Server{
		Protocols: &protocols,
		ConnContext: func(ctx context.Context, conn net.Conn) context.Context {
			return context.WithValue(ctx, connKey{}, conn)
		},
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			message, _ := io.ReadAll(request.Body)
			line, _, _ := strings.Cut(string(message), "\r\n")
			_, _ = fmt.Fprintf(writer, "%s %s %s", request.Header.Get("Afakt-Workload-Id"),
				request.Header.Get("Afakt-Profile"), line)
			_ = http.NewResponseController(writer).Flush()

			conn, ok := request.Context().Value(connKey{}).(net.Conn)
			if ok && strings.Contains(line, "/cut") {
				_ = conn.Close()
			}
		}),
	}

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(func() { _ = server.Close() })

	return path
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

	path := serve(t)
	folder := filepath.Dir(path)
	proxy, certificate, err := newModelProxy(slog.New(slog.NewTextHandler(&logs, nil)),
		"workload-1", "claude-code:try", path)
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
	check("/cut", answer+"/cut HTTP/1.1")
	requireOK(t, os.Chmod(folder, 0o755)) //nolint:gosec // The proxy has to refuse it.
	check("/open", refused)
	check("/open", refused)
	requireOK(t, os.Chmod(folder, 0o700)) //nolint:gosec // A folder needs the search bit.
	check("/two", answer+"/two HTTP/1.1")

	if strings.Count(logs.String(), errFolder.Error()+"\"\n") != 1 ||
		strings.Count(logs.String(), "\n") != 1 {
		t.Errorf("got the log %q, want one line with %q", &logs, errFolder)
	}
}

// The proxy refuses each of these before it sends a byte, and changes nothing.
func TestRefusedSockets(t *testing.T) {
	t.Parallel()

	if errNoSocket.Error() != "link.sock or its folder is missing" {
		t.Fatalf("errNoSocket = %q", errNoSocket)
	}

	for name, test := range map[string]struct {
		path   string
		change func(socket *serverSocket)
		reason error
	}{
		"no folder":          {"none/link.sock", nil, errNoSocket},
		"link to the folder": {"folder/link.sock", nil, errFolder},
		"open folder": {socketName, func(socket *serverSocket) {
			_ = os.Chmod(filepath.Dir(socket.path), 0o755) //nolint:gosec // The proxy has to refuse it.
		}, errFolder},
		"no socket":          {"none", nil, errNoSocket},
		"file":               {"file", nil, errSocket},
		"link to the socket": {"link", nil, errSocket},
		"another owner":      {socketName, func(socket *serverSocket) { socket.uid++ }, errSocket},
		"no server":          {"left", nil, errNoAnswer},
		"another user's server": {socketName, func(socket *serverSocket) {
			socket.peerUID = func(uintptr) (int, error) { return socket.uid + 1, nil }
		}, errPeer},
		"unknown user's server": {socketName, func(socket *serverSocket) {
			socket.peerUID = func(uintptr) (int, error) { return socket.uid, errUnknown }
		}, errPeer},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			listener, link := listen(t)
			folder := filepath.Dir(link)

			leaveSocket(t, folder+"/left")
			requireOK(t, errors.Join(os.Symlink(folder, folder+"/folder"),
				os.Symlink(link, folder+"/link"), os.WriteFile(folder+"/file", nil, 0o600)))

			var logs bytes.Buffer

			log := slog.New(slog.NewTextHandler(&logs, nil))
			socket := newServerSocket(log, filepath.Join(folder, test.path))

			if test.change != nil {
				test.change(socket)
			}

			requireRefusal(t, socket, listener)

			if !strings.Contains(logs.String(), test.reason.Error()) ||
				strings.Contains(logs.String(), folder) {
				t.Errorf("got the log %q, want %q without the path", &logs, test.reason)
			}
		})
	}
}

// A dial that the guest cancels says nothing about the server. The log then still
// has each new reason of the other dials, and none twice in a row.
func TestCanceledDials(t *testing.T) {
	t.Parallel()

	path := serve(t)
	leaveSocket(t, path+".left")

	reasons := map[string]error{path: nil, path + ".none": errNoSocket, path + ".left": errNoAnswer}

	rapid.Check(t, func(run *rapid.T) {
		var (
			logs bytes.Buffer
			last error
		)

		socket := newServerSocket(slog.New(slog.NewTextHandler(&logs, nil)), path)

		for range rapid.IntRange(1, 8).Draw(run, "dials") {
			socket.path = rapid.SampledFrom(slices.Sorted(maps.Keys(reasons))).Draw(run, "path")
			canceled := rapid.Bool().Draw(run, "canceled")
			want, line := reasons[socket.path], ""

			switch {
			case canceled:
				want = context.Canceled
			case want != nil && !errors.Is(want, last):
				line = want.Error()

				fallthrough
			default:
				last = want
			}

			logs.Reset()

			err := dialOnce(t.Context(), socket, canceled)
			if !errors.Is(err, want) || !strings.Contains(logs.String(), line) ||
				(line == "") != (logs.Len() == 0) {
				run.Fatalf("got %v and the log %q, want %v and %q", err, &logs, want, line)
			}
		}
	})
}

// dialOnce dials with a context that may have ended, and returns the error. If it
// connects, it waits until the server has taken the connection. Otherwise a slow
// server's queue fills up, and the system refuses the next dial.
func dialOnce(ctx context.Context, socket *serverSocket, canceled bool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	if canceled {
		cancel()
	}

	conn, err := socket.dial(ctx)
	if err != nil {
		return err
	}

	// The server closes its end after this one, and only once it has accepted it.
	if half, ok := conn.(*net.UnixConn); ok {
		_ = half.CloseWrite() // Fails only if the server has closed already.
	}

	_, err = io.Copy(io.Discard, conn)

	return errors.Join(err, conn.Close())
}

// requireRefusal wants the proxy to refuse a request without a byte to the server
// behind listener.
func requireRefusal(t *testing.T, socket *serverSocket, listener net.Listener) {
	t.Helper()

	received := make(chan int, 1)

	go func() {
		defer close(received)

		for conn, err := listener.Accept(); err == nil; conn, err = listener.Accept() {
			// A proxy that sends something would wait for an answer.
			_ = conn.SetReadDeadline(time.Now().Add(time.Second))
			sent, _ := io.ReadAll(conn)
			_ = conn.Close()

			received <- len(sent)
		}
	}()

	before := mode(filepath.Dir(socket.path))
	proxy, certificate, err := socket.proxy("workload-1", "claude-code:try")
	requireOK(t, err)

	if got := agent(t, proxy, certificate)("/"); got != refused {
		t.Errorf("got %q, want %q", got, refused)
	}

	if after := mode(filepath.Dir(socket.path)); after != before {
		t.Errorf("the folder was %q and is %q", before, after)
	}

	// This connection comes after any that the proxy made, and sends one byte.
	conn, err := new(net.Dialer).DialContext(t.Context(), unixSocket, listener.Addr().String())
	if conn == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	_, err = conn.Write([]byte{0})
	requireOK(t, errors.Join(err, conn.Close()))

	total := <-received
	for total == 0 {
		total += <-received
	}

	if total != 1 {
		t.Errorf("the server got %d bytes of the request", total)
	}
}

// mode returns the mode of the file at path, or "" if there's none.
func mode(path string) string {
	info, err := os.Lstat(path)
	if err != nil {
		return ""
	}

	return info.Mode().String()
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

	link := modelLink(func(context.Context) (net.Conn, error) {
		client, peer := net.Pipe()

		t.Cleanup(func() { _ = peer.Close() })

		// Fill a small buffer, then stop reading and keep the connection open.
		go func() { _, _ = io.CopyN(io.Discard, peer, 8<<10) }()

		return client, nil
	}, "workload", "claude-code:one", faults.LogReporter{Log: log})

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

	stop, err := ConnectModel("workload-1", model, &config)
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
		stop, err := ConnectModel(profile, model, &cfg)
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
