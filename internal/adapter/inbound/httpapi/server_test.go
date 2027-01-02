// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/support/health"
)

const (
	apiVersion   = "test"
	statusSocket = "AFAKT_TEST_STATUS_SOCKET"
)

var errNotOwn = errors.New("not the server's own file")

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// fakeFiles has every file in place, unless add is an error.
type fakeFiles struct {
	add      error
	asked    chan context.Context // The service of each Present.
	watching chan struct{}        // Closed once Watch has ended.
}

func (f fakeFiles) Add(string, string) error { return f.add }

func (f fakeFiles) Present(service context.Context, _ ...string) bool {
	f.asked <- service

	return true
}

// Watch ends late, so that a server that doesn't wait for it is gone by then.
func (f fakeFiles) Watch(service context.Context, _ time.Duration) {
	<-service.Done()
	<-time.After(50 * time.Millisecond)
	close(f.watching)
}

// newAPI returns a server without services, on a free port and the socket.
func newAPI(host, socket string) *httpapi.Server {
	api := new(httpapi.Server)
	api.Version, api.Host, api.Socket = apiVersion, host, socket
	api.Requests, api.Checks = new(httpapi.Requests), health.Checks{}
	api.Files = fakeFiles{nil, make(chan context.Context, 1), make(chan struct{})}

	return api
}

// holdPulls makes api's download of an image send to the first channel, and answer once
// the second one is closed.
func holdPulls(api *httpapi.Server) (chan struct{}, chan struct{}) {
	busy, held := make(chan struct{}), make(chan struct{})
	api.Pull = func(context.Context, string) (string, error) {
		busy <- struct{}{}

		<-held

		return "", nil
	}

	return busy, held
}

// listening sends the address of each new listener that logs message.
type listening struct {
	slog.Handler

	addresses chan string
	message   string
}

func (l listening) Handle(ctx context.Context, record slog.Record) error {
	if record.Message == l.message {
		record.Attrs(func(attr slog.Attr) bool {
			l.addresses <- attr.Value.String()

			return false
		})
	}

	return errors.Join(l.Handler.Handle(ctx, record))
}

// run serves api until the test ends or calls the function that it returns, and returns
// its TCP address. The channel is closed once Serve has returned.
func run(
	t *testing.T, api *httpapi.Server, logs *strings.Builder,
) (string, func(), <-chan struct{}) {
	t.Helper()

	addresses, ended := make(chan string, 2), make(chan struct{})
	log := slog.New(listening{slog.NewTextHandler(logs, nil), addresses, "listening"})
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))

	var err error

	go func() {
		defer close(ended)

		err = api.Serve(ctx, log)
	}()

	stop := sync.OnceFunc(func() {
		cancel()
		<-ended
		requireOK(t, err)

		files, _ := api.Files.(fakeFiles)
		select {
		case <-files.watching:
		default:
			t.Error("the server left before it stopped watching its files")
		}
	})
	t.Cleanup(stop)

	var tcp string

	for range 1 + min(len(api.Socket), 1) {
		select {
		case address := <-addresses:
			if address != api.Socket {
				tcp = address
			}
		case <-ended:
			t.Fatal(err)
		}
	}

	return tcp, stop, ended
}

// The web UI's addresses get its handler and no route of the API. A server that can't open
// each of them ends, and leaves none open.
func TestServeWeb(t *testing.T) {
	t.Parallel()

	var listening net.ListenConfig

	free, err := listening.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)

		return
	}

	address := free.Addr().String()
	requireOK(t, free.Close())

	api := newAPI("127.0.0.1", "")
	api.Web, api.WebAddresses = http.NotFoundHandler(), []string{address}
	_, stop, _ := run(t, api, new(strings.Builder))

	if status, _ := ask(t, "tcp", address, "GET /api/v1/health"); status != http.StatusNotFound {
		t.Error("the web UI's address answered", status)
	}

	stop()

	api = newAPI("127.0.0.1", "")
	// The second one finds the port in use.
	api.Web, api.WebAddresses = http.NotFoundHandler(), []string{address, address}

	err = api.Serve(t.Context(), slog.New(slog.DiscardHandler))
	if err == nil || !strings.Contains(err.Error(), address+" of server.web_addresses") {
		t.Fatal("want an error that names the setting and the address:", err)
	}

	var dialer net.Dialer

	_, err = dialer.DialContext(t.Context(), "tcp", address)
	if err == nil {
		t.Error("the first listener is still open")
	}
}

// ask sends a request without a body, and returns the answer's status and body.
func ask(t *testing.T, network, address, target string) (int, string) {
	t.Helper()

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), network, address)
	if err != nil {
		t.Error(err) // Fatal is only for the test's own goroutine.

		return 0, ""
	}

	requireOK(t, conn.SetDeadline(time.Now().Add(4*time.Second)))

	status, _, body := send(conn, target, 0, "")

	return status, body
}

// wantStatus asks for the server's status on its socket.
func wantStatus(t *testing.T, socket string, pid, requests int) {
	t.Helper()

	want := serverv1.ServerStatus{Version: apiVersion, Pid: pid, Requests: requests}
	status, body := ask(t, unixNetwork, socket, "GET /api/v1/server")

	var got serverv1.ServerStatus

	err := json.NewDecoder(strings.NewReader(body)).Decode(&got)
	if err != nil || status != http.StatusOK || got != want {
		t.Errorf("status: got %d %s, %v, want %+v", status, body, err, want)
	}
}

// socketFolder returns a private folder whose path is short enough for a socket.
func socketFolder(t *testing.T) string {
	t.Helper()

	//nolint:usetesting // A path below Bazel's own folder is too long for a socket.
	folder, err := os.MkdirTemp("/tmp", "afakt")
	requireOK(t, err)
	t.Cleanup(func() { requireOK(t, os.RemoveAll(folder)) })

	return folder
}

func TestServe(t *testing.T) {
	t.Parallel()

	socket := filepath.Join(socketFolder(t), "server.sock")

	t.Run("both", func(t *testing.T) {
		t.Parallel()

		api := newAPI("127.0.0.1", socket)
		tcp, stop, _ := run(t, api, new(strings.Builder))

		for network, address := range map[string]string{tcpNetwork: tcp, unixNetwork: socket} {
			status, body := ask(t, network, address, "GET /healthz")
			if status != http.StatusOK {
				t.Errorf("%s: got %d %s", network, status, body)
			}
		}

		stop()

		_, err := os.Lstat(socket)
		if !os.IsNotExist(err) {
			t.Errorf("the socket after the server's end: %v", err)
		}
	})

	t.Run("IPv6", func(t *testing.T) {
		t.Parallel()

		var listen net.ListenConfig

		free, err := listen.Listen(t.Context(), "tcp6", "[::1]:0")
		if err != nil {
			t.Skipf("this computer has no IPv6: %v", err)

			return
		}

		requireOK(t, free.Close())

		api := newAPI("::1", "")
		tcp, _, _ := run(t, api, new(strings.Builder))

		status, body := ask(t, tcpNetwork, tcp, "GET /healthz")
		if status != http.StatusOK {
			t.Errorf("got %d %s", status, body)
		}
	})
}

// One route of each private group is there, and refused over TCP, where the server can't
// tell who asks.
func TestRoutes(t *testing.T) {
	t.Parallel()

	const pulls = "POST /api/v1/image-pulls"

	api := newAPI("127.0.0.1", "")
	without, _, _ := run(t, api, new(strings.Builder))

	api = newAPI("127.0.0.1", "")
	api.Pull = func(context.Context, string) (string, error) { return "", nil }
	tcp, _, _ := run(t, api, new(strings.Builder))

	for _, target := range []string{
		"GET /api/v1/server", "GET /api/v1/secrets", "POST /api/v1/secrets",
		"GET /api/v1/llm-profiles", "POST /api/v1/agent-launch-requests", pulls,
	} {
		status, body := ask(t, tcpNetwork, tcp, target)
		if status != http.StatusForbidden || !strings.Contains(body, "not-allowed") {
			t.Errorf("%s: got %d %s", target, status, body)
		}
	}

	status, body := ask(t, tcpNetwork, tcp, "GET /api/v1/health")
	if status != http.StatusOK {
		t.Errorf("health: got %d %s", status, body)
	}

	status, body = ask(t, tcpNetwork, without, pulls)
	if status != http.StatusNotFound {
		t.Errorf("without a way to download images: got %d %s", status, body)
	}
}

// The server makes its own folder private before it looks for a leftover socket, and says
// so without the path. It keeps a file in the socket's place, and names it in the error.
func TestSocketFolder(t *testing.T) {
	t.Parallel()

	var logs strings.Builder

	runtime := filepath.Join(socketFolder(t), "run")
	requireOK(t, os.Mkdir(runtime, 0o755)) // #nosec G301 -- Exercise the repair.

	path := filepath.Join(runtime, "server.sock")

	left, err := net.ListenUnix(unixNetwork, &net.UnixAddr{Name: path, Net: unixNetwork})
	requireOK(t, err)
	left.SetUnlinkOnClose(false)
	requireOK(t, left.Close())

	api := newAPI("127.0.0.1", path)
	api.Runtime = runtime

	_, stop, _ := run(t, api, &logs)
	wantStatus(t, path, os.Getpid(), 0)
	stop()

	info, err := os.Stat(runtime)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("folder after the start: %v, %v", info, err)
	}

	const warning = `"changed a folder's permissions" folder=socket before=drwxr-xr-x after=drwx------`
	if !strings.Contains(logs.String(), warning) ||
		strings.Contains(strings.ReplaceAll(logs.String(), "address="+path, ""), runtime) {
		t.Errorf("the log: %s", &logs)
	}

	api.Files = fakeFiles{errNotOwn, nil, nil}

	err = api.Serve(t.Context(), slog.New(slog.DiscardHandler))

	_, gone := os.Lstat(path)
	if !errors.Is(err, errNotOwn) || !os.IsNotExist(gone) {
		t.Errorf("a socket that isn't the server's own: %v, and after it %v", err, gone)
	}

	requireOK(t, os.WriteFile(path, nil, 0o600))

	err = api.Serve(t.Context(), slog.New(slog.DiscardHandler))

	_, kept := os.Lstat(path)
	if err == nil || !strings.Contains(err.Error(), path) || kept != nil {
		t.Errorf("a file in the socket's place: %v, and after it %v", err, kept)
	}
}

// The server doesn't start in a folder that a symbolic link stands for, or on a port that's
// taken, and leaves no socket behind.
func TestServeRefuses(t *testing.T) {
	t.Parallel()

	folder := socketFolder(t)
	link, socket := filepath.Join(folder, "link"), filepath.Join(folder, "server.sock")
	requireOK(t, os.Symlink(folder, link))

	var listen net.ListenConfig

	taken, err := listen.Listen(t.Context(), tcpNetwork, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(func() { _ = taken.Close() })

	linked := newAPI("127.0.0.1", filepath.Join(link, "server.sock"))
	linked.Runtime = link

	busy := newAPI("127.0.0.1", socket)
	busy.Port = netip.MustParseAddrPort(taken.Addr().String()).Port()

	// A server that starts by mistake ends without an error.
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	err = linked.Serve(ctx, slog.New(slog.DiscardHandler))
	if !errors.Is(err, syscall.ENOTDIR) {
		t.Errorf("a link in the folder's place: %v", err)
	}

	err = busy.Serve(ctx, slog.New(slog.DiscardHandler))
	if !errors.Is(err, syscall.EADDRINUSE) {
		t.Errorf("a taken port: %v", err)
	}

	_, err = os.Lstat(socket)
	if !os.IsNotExist(err) {
		t.Errorf("the socket after both: %v", err)
	}
}

// Only a real process shows its own number, and leaves its socket when it's killed.
//
//nolint:paralleltest // Until it runs its program, a new process holds the sockets of other tests.
func TestServerStatus(t *testing.T) {
	// The test starts itself again as the server.
	if socket := os.Getenv(statusSocket); socket != "" {
		api := newAPI("127.0.0.1", socket)
		requireOK(t, api.Serve(t.Context(), slog.New(slog.NewTextHandler(os.Stdout, nil))))

		return
	}

	socket := filepath.Join(socketFolder(t), "server.sock")

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	for range 2 {
		//nolint:gosec // This test binary.
		child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestServerStatus$",
			"-test.timeout=1m")

		child.Env = append(os.Environ(), statusSocket+"="+socket)

		output, err := child.StdoutPipe()
		requireOK(t, err)
		requireOK(t, child.Start())

		lines := bufio.NewScanner(output)
		for lines.Scan() && !strings.Contains(lines.Text(), "address="+socket) {
			t.Log(lines.Text())
		}

		wantStatus(t, socket, child.Process.Pid, 0)
		requireOK(t, child.Process.Kill())

		_ = child.Wait() // Reports the kill.
	}
}

func TestStatusCount(t *testing.T) {
	t.Parallel()

	socket := filepath.Join(socketFolder(t), "server.sock")
	api := newAPI("127.0.0.1", socket)
	busy, held := holdPulls(api)
	run(t, api, new(strings.Builder))

	wantStatus(t, socket, os.Getpid(), 0)

	answered := pull(t, socket)

	<-busy
	wantStatus(t, socket, os.Getpid(), 1)
	close(held)
	<-answered
	wantStatus(t, socket, os.Getpid(), 0)
}

// pull asks for an image, and returns what gets closed after the answer.
func pull(t *testing.T, socket string) <-chan struct{} {
	t.Helper()

	answered := make(chan struct{})

	go func() {
		defer close(answered)

		const body = `{"reference":"latest"}`

		var dialer net.Dialer

		conn, err := dialer.DialContext(t.Context(), unixNetwork, socket)
		if err != nil {
			t.Error(err)

			return
		}

		status, _, answer := send(conn, "POST /api/v1/image-pulls", len(body), body)
		if status != http.StatusOK {
			t.Errorf("image pull: %d %s", status, answer)
		}
	}()

	return answered
}

//nolint:paralleltest // The signal reaches the server of each test in this process.
func TestSIGHUPWaitsForRequest(t *testing.T) {
	// This also keeps a signal after the server's end from ending the test.
	hangups := make(chan os.Signal, 1)
	signal.Notify(hangups, syscall.SIGHUP)
	t.Cleanup(func() { signal.Stop(hangups) })

	socket := filepath.Join(socketFolder(t), "server.sock")
	api := newAPI("127.0.0.1", socket)
	busy, held := holdPulls(api)
	tcp, _, ended := run(t, api, new(strings.Builder))
	answered := pull(t, socket)

	<-busy

	self, err := os.FindProcess(os.Getpid())
	requireOK(t, err)

	for range 2 {
		requireOK(t, self.Signal(syscall.SIGHUP))
		<-hangups
	}

	status, body := ask(t, tcpNetwork, tcp, "GET /readyz")
	if status != http.StatusOK || !strings.Contains(body, `"socket":true`) {
		t.Errorf("another request after SIGHUP: %d %s", status, body)
	}

	wantStatus(t, socket, os.Getpid(), 1)
	close(held)
	<-answered

	select {
	case <-ended:
	case <-time.After(4 * time.Second):
		t.Fatal("the server goes on without a request")
	}

	// Otherwise, the check would call the socket lost that the server itself deletes.
	files, _ := api.Files.(fakeFiles)
	if service := <-files.asked; service.Err() == nil {
		t.Error("the check of the socket goes on after the server's end")
	}
}
