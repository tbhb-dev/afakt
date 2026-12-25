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
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/support/faults"
)

const (
	refused    = "503 server-unavailable"
	socketName = "link.sock"
	network    = "unix"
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
	listener, err := net.ListenUnix(network, &net.UnixAddr{Name: path, Net: network})
	requireOK(t, err)
	t.Cleanup(func() { _ = errors.Join(listener.Close(), os.RemoveAll(dir)) })

	return listener, path
}

// leaveSocket makes a socket at path that nobody listens on.
func leaveSocket(t *testing.T, path string) {
	t.Helper()

	left, err := net.ListenUnix(network, &net.UnixAddr{Name: path, Net: network})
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
			dialer := newModelDialer(slog.New(slog.DiscardHandler), proxy)

			return dialer.Dial(ctx, llmproxy.Name, 443)
		},
	}

	return func(target string) string {
		t.Helper()

		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
			"https://"+llmproxy.Name+target, nil)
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
	conn, err := new(net.Dialer).DialContext(t.Context(), network, listener.Addr().String())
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

// silentDial drains the HTTP/2 connection without sending any frames.
func silentDial(context.Context) (net.Conn, error) {
	client, peer := net.Pipe()
	go func() {
		_, _ = io.Copy(io.Discard, peer)
		_ = peer.Close()
	}()

	return client, nil
}

func TestFrozenUpload(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var logs bytes.Buffer

		link := modelLink(silentDial, "workload", "claude-code:one",
			faults.LogReporter{Log: limitedLogger(&logs, maxModelLog)})

		harness, supervisor := net.Pipe()
		defer func() { _ = harness.Close() }()

		ctx, cancel := context.WithTimeout(t.Context(), 31*time.Second)
		defer cancel()

		finished, uploaded := make(chan struct{}), make(chan error, 1)
		start := time.Now()

		go func() {
			defer close(finished)

			llmproxy.Serve(ctx, supervisor, link)
		}()
		go func() {
			_, err := io.WriteString(harness, "POST /v1/messages HTTP/1.1\r\nHost: "+llmproxy.Name+
				"\r\nContent-Length: 524288\r\n\r\n"+strings.Repeat("x", 512<<10))
			uploaded <- err
		}()

		answer, err := http.ReadResponse(bufio.NewReader(harness), nil)
		if err != nil || answer == nil || answer.Body == nil {
			t.Fatal(err)

			return
		}

		_, err = io.Copy(io.Discard, answer.Body)
		requireOK(t, errors.Join(err, answer.Body.Close()))
		synctest.Wait()
		<-finished

		if answer.StatusCode != http.StatusGatewayTimeout ||
			answer.Header.Get("Afakt-Llm-Gateway-Error") != "server-hung" || !answer.Close ||
			time.Since(start) > 31*time.Second || <-uploaded == nil ||
			strings.Count(logs.String(), "fault=server-hangs") != 1 {
			t.Errorf("frozen upload: %s, %v, log %q", answer.Status, answer.Header, &logs)
		}
	})
}

func TestLogsSilence(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	log := limitedLogger(&logs, maxModelLog)
	proxy, certificate, err := newModelProxy(log, "workload", "claude-code:one", serve(t))
	requireOK(t, err)

	if answer := agent(t, proxy, certificate)("/ready"); !strings.HasPrefix(answer, "200 ") {
		t.Fatalf("responsive server: %s", answer)
	}

	synctest.Test(t, func(t *testing.T) {
		reporter := faults.LogReporter{Log: log}
		attempts := 0
		link := modelLink(func(ctx context.Context) (net.Conn, error) {
			attempts++

			return silentDial(ctx)
		}, "workload", "claude-code:one", reporter)

		for range 3 {
			start := time.Now()

			checkModelLinkFailure(t, link, 31*time.Second, os.ErrDeadlineExceeded)
			synctest.Wait()

			since := start.Add(30 * time.Second).Format("2006-01-02T15:04:05.000Z07:00")
			want := `level=ERROR msg=fault fault=server-hangs subject="afakt server" state=unresolved since=` + since +
				` tries=1 last_error="no answer to the model request" source=llmlink.send`

			if !strings.HasSuffix(strings.TrimSuffix(logs.String(), "\n"), want) {
				t.Errorf("log %q lacks %q", &logs, want)
			}
		}

		checkModelLinkFailure(t, link, time.Second, context.DeadlineExceeded)

		down := modelLink(func(context.Context) (net.Conn, error) {
			return nil, os.ErrDeadlineExceeded
		}, "workload", "claude-code:one", reporter)
		checkModelLinkFailure(t, down, time.Second, os.ErrDeadlineExceeded)
		time.Sleep(30 * time.Second) // Let the abandoned connection's ping expire.
		synctest.Wait()

		if attempts != 4 || strings.Count(logs.String(), "\n") != 3 {
			t.Errorf("got %d dials and log %q", attempts, &logs)
		}
	})
}

func checkModelLinkFailure(t *testing.T, link *llmlink.Client, limit time.Duration, want error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()

	answer, err := link.Send(ctx, llmproxy.Name, strings.NewReader("private input"))
	if answer.Body != nil {
		_ = answer.Body.Close()
	}

	if !errors.Is(err, want) {
		t.Errorf("got %v, want %v", err, want)
	}
}
