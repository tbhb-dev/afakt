// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/temporalserver"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/config"
)

const (
	unixNetwork = "unix"
	webMark     = "web "    // Before the address of the web UI's listener.
	routeMark   = "routes " // Before the patterns of the API's routes, one on each line.
	ownComputer = "127.0.0.1"
)

// Capture the actual ephemeral ports without reserving and releasing a port.
type listenerLog struct {
	slog.Handler

	addresses chan string
}

func (l listenerLog) Handle(ctx context.Context, record slog.Record) error {
	// First, because a test that has the addresses can read the log.
	err := l.Handler.Handle(ctx, record)

	// Only a test that logs debug records gets this far with them.
	if record.Message == "serving routes" {
		record.Attrs(func(attr slog.Attr) bool {
			patterns, _ := attr.Value.Any().([]string)
			l.addresses <- routeMark + strings.Join(patterns, "\n")

			return true
		})
	}

	mark, web := "", record.Message == "listening for the web UI"
	if web {
		mark = webMark
	}

	if web || record.Message == "listening" {
		record.Attrs(func(attr slog.Attr) bool {
			if attr.Key == "address" {
				l.addresses <- mark + attr.Value.String()
			}

			return true
		})
	}

	return err //nolint:wrapcheck // slog ignores it, and no test looks at it.
}

func (l listenerLog) WithAttrs(attrs []slog.Attr) slog.Handler {
	return listenerLog{l.Handler.WithAttrs(attrs), l.addresses}
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// socketFolder returns a private folder whose path is short enough for a socket.
func socketFolder(t *testing.T) string {
	t.Helper()

	//nolint:usetesting // Bazel's own folder is too long for a socket.
	folder, err := os.MkdirTemp("/tmp", "afakt")
	requireOK(t, err)
	t.Cleanup(func() { requireOK(t, os.RemoveAll(folder)) })

	return folder
}

// askForDump asks this process for a stack dump, on a system that has the signal. If the
// server doesn't catch it, the test's process ends.
func askForDump(t *testing.T) {
	t.Helper()

	self, err := os.FindProcess(os.Getpid())
	requireOK(t, err)

	if self.Signal(syscall.Signal(0)) == nil {
		requireOK(t, self.Signal(syscall.SIGQUIT))
	}
}

const temporalAddress, temporalNamespace = "AFAKT_TEMPORAL_ADDRESS", "AFAKT_TEMPORAL_NAMESPACE"

// TestMain starts one Temporal for all servers. A server leaves its embedded one running
// until the process ends, and one for each took over a gigabyte of memory.
func TestMain(m *testing.M) {
	temporal := temporalserver.Start("test")

	err := errors.Join(os.Setenv(temporalAddress, temporal.GetFrontendHostPort()),
		os.Setenv(temporalNamespace, temporal.GetDefaultNamespace()))
	if err != nil {
		panic(err)
	}

	os.Exit(m.Run())
}

func listenerConfig(host, socket string) config.Config {
	var unset config.Config

	addresses := unset.Addresses
	addresses.TemporalAddress = os.Getenv(temporalAddress)
	addresses.TemporalNamespace = os.Getenv(temporalNamespace)

	return config.Config{
		Addresses:            addresses,
		Folders:              unset.Folders,
		PostgresPasswordFile: "", NATSCredsFile: "", WebhookSecretFile: "",
		Version: "test",

		Port: 0, Source: "test", WorkerName: "",
		Server: config.Server{
			API: host, Socket: socket,
			UnauthenticatedBinds: []string{"loopback", "unix", "100.64.0.0/10"},
			WebOrigin:            "", WebAddresses: nil, WebPort: 0,
		},
	}
}

func TestRunRefusesWildcard(t *testing.T) {
	t.Parallel()

	addresses := make(chan string, 1)
	log := slog.New(listenerLog{slog.Default().Handler(), addresses})

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	err := Run("")(ctx, log, listenerConfig("0.0.0.0", ""))
	if !errors.Is(err, config.ErrBind) {
		t.Errorf("Run: %v, want ErrBind", err)
	}

	select {
	case address := <-addresses:
		t.Errorf("refused listener started on %s", address)
	default:
	}
}

// webConfig is listenerConfig with a web UI on this computer's address.
func webConfig(t *testing.T) config.Config {
	t.Helper()

	state := stateFolder(t)
	cfg := listenerConfig(ownComputer, filepath.Join(socketFolder(t), "s"))
	cfg.Folders.Store, cfg.Folders.Cache = state, state
	cfg.Server.WebOrigin = "http://afakt.localhost:8082"
	cfg.Server.WebAddresses = []string{ownComputer}

	return cfg
}

// runWeb runs a whole server with cfg until ctx ends.
func runWeb(ctx context.Context, cfg config.Config, addresses chan string) error {
	debug := &slog.HandlerOptions{AddSource: false, Level: slog.LevelDebug, ReplaceAttr: nil}
	log := slog.New(listenerLog{slog.NewTextHandler(os.Stderr, debug), addresses})

	var noImages secrets.Pull

	return run(ctx, log, cfg, secretstoretest.NewFake(0), secretProviders(""), noProvider(),
		noImages)
}

// The web UI's listener has a closed list of routes. This sends it each route that the same
// server has on the API, also one that a later change adds, because the server lists them.
func TestWebListenerRoutes(t *testing.T) {
	t.Parallel()

	cfg := webConfig(t)
	addresses, done := make(chan string, 4), make(chan error, 1)
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))

	go func() { done <- runWeb(ctx, cfg, addresses) }()

	t.Cleanup(func() {
		cancel()
		requireOK(t, <-done)
	})

	var (
		web      string
		patterns []string
	)

	for web == "" || patterns == nil {
		select {
		case message := <-addresses:
			if address, found := strings.CutPrefix(message, webMark); found {
				web = address
			}

			if list, found := strings.CutPrefix(message, routeMark); found {
				patterns = strings.Split(list, "\n")
			}
		case err := <-done:
			t.Fatal(err)
		}
	}

	for _, known := range []string{
		"POST /api/v1/secrets", "GET /api/v1/server", "POST /webhooks/github", "GET /readyz",
	} {
		if !slices.Contains(patterns, known) {
			t.Fatal("the list of routes lacks", known, patterns)
		}
	}

	refusesRoutes(t, web, patterns)
}

// webSender returns what sends a request to the web listener as its own page would, which
// passes every check, so that only the closed list is left to refuse it.
func webSender(t *testing.T, web string) func(method, path string) (int, string) {
	t.Helper()

	return func(method, path string) (int, string) {
		t.Helper()

		req, err := http.NewRequestWithContext(t.Context(), method, "http://"+web+path, nil)
		requireOK(t, err)

		req.Host = "afakt.localhost:8082"
		req.Header.Set("Sec-Fetch-Site", "same-origin")

		resp, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)

			return 0, ""
		}

		defer func() { _ = resp.Body.Close() }()

		body, err := io.ReadAll(resp.Body)
		requireOK(t, err)

		return resp.StatusCode, string(body)
	}
}

func refusesRoutes(t *testing.T, web string, patterns []string) {
	t.Helper()

	send := webSender(t, web)
	_, page := send(http.MethodGet, "/")
	wildcard := regexp.MustCompile(`\{[^}]*\}`)

	for _, pattern := range patterns {
		methods := []string{http.MethodGet, http.MethodPost}

		method, path, named := strings.Cut(pattern, " ")
		if named {
			methods = []string{method}
		} else {
			path = pattern
		}

		path = wildcard.ReplaceAllString(path, "x")

		for _, method := range methods {
			status, body := send(method, path)
			if !closed(pattern, method, path, status, body, page) {
				t.Errorf("%s %s of %q: %d %s", method, path, pattern, status, body)
			}
		}
	}
}

// closed says whether the web listener's answer to a route of the API is the right one.
// Only health is the API's answer. Outside /api/, a GET gets the page.
func closed(pattern, method, path string, status int, body, page string) bool {
	switch {
	case pattern == "GET /api/v1/health":
		return status == http.StatusOK && body != page
	case strings.HasPrefix(path, "/api/"):
		return status == http.StatusNotFound
	case method == http.MethodGet:
		return status == http.StatusOK && body == page
	default:
		return status == http.StatusMethodNotAllowed
	}
}

// The server opens all of the web UI's addresses, or ends and leaves none open.
func TestWebListenerAllOrNone(t *testing.T) {
	t.Parallel()

	var listening net.ListenConfig

	free, err := listening.Listen(t.Context(), "tcp", ownComputer+":0")
	if err != nil {
		t.Fatal(err)

		return
	}

	address := free.Addr().String()
	requireOK(t, free.Close())

	cfg := webConfig(t)
	// The second one finds the port in use.
	cfg.Server.WebAddresses = []string{ownComputer, ownComputer}
	_, port, err := net.SplitHostPort(address)
	requireOK(t, err)

	number, err := strconv.ParseUint(port, 10, 16)
	requireOK(t, err)

	cfg.Server.WebPort = uint16(number)

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	err = runWeb(ctx, cfg, make(chan string, 4))
	if err == nil || !strings.Contains(err.Error(), address+" of server.web_addresses") {
		t.Fatal("want an error that names the setting and the address:", err)
	}

	for network, left := range map[string]string{"tcp": address, unixNetwork: cfg.Server.Socket} {
		again, err := listening.Listen(t.Context(), network, left)
		if err != nil {
			t.Fatal(err)

			return
		}

		requireOK(t, again.Close())
	}
}
