// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/web"
	"go.tbhb.dev/afakt/internal/modules/web/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/health"
)

const (
	origin = "http://afakt.localhost:8082"
	host   = "afakt.localhost:8082"
	route  = "/api/v1/system/health"
	right  = "Host: " + host + "\r\nSec-Fetch-Site: same-origin\r\n"
	// patience is how long a test waits for what should happen at once.
	patience = 10 * time.Second
)

type listenFunc = func(ctx context.Context, network, address string) (net.Listener, error)

// opened has the listeners that a module opened, each on a free port instead of the
// configured one.
type opened struct{ listeners []net.Listener }

func (o *opened) listen(ctx context.Context, network, _ string) (net.Listener, error) {
	listener, err := new(net.ListenConfig).Listen(ctx, network, "127.0.0.1:0")
	if err == nil {
		o.listeners = append(o.listeners, listener)
	}

	return listener, err
}

// config returns a configuration with an origin and this many addresses.
func config(addresses int) web.Config {
	all := make([]string, addresses)
	for index := range all {
		all[index] = "127.0.0.1"
	}

	return web.Config{Origin: origin, Addresses: all, Port: 8082}
}

func permitted(netip.Addr) bool { return true }

func deps(config web.Config, listen listenFunc) afaktserver.Deps {
	return afaktserver.Deps{
		Config: config, Log: slog.New(slog.DiscardHandler), Permits: permitted, Listen: listen,
	}
}

func module(t *testing.T, deps afaktserver.Deps) *afaktserver.Module {
	t.Helper()

	built, err := afaktserver.New(deps)
	if err != nil || built == nil {
		panic(err) // t.Fatal doesn't end the flow for nilaway.
	}

	return built
}

// started returns a module with handler on the health route, after its Start.
func started(t *testing.T, deps afaktserver.Deps, handler http.HandlerFunc) *afaktserver.Module {
	t.Helper()

	built := module(t, deps)

	err := built.Routes().Handle("GET "+route, handler)
	if err != nil {
		t.Fatal(err)
	}

	err = built.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return built
}

// run runs built until stop, and ended has what Run returned.
func run(t *testing.T, built *afaktserver.Module) (context.CancelFunc, <-chan error) {
	t.Helper()

	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)

	ended := make(chan error, 1)
	go func() { ended <- built.Run(ctx) }()

	return stop, ended
}

// result returns what Run returned, within the drain's deadline and some slack.
func result(t *testing.T, ended <-chan error) error {
	t.Helper()

	select {
	case err := <-ended:
		return err
	case <-time.After(health.Timeout + patience):
		t.Fatal("Run didn't return")

		return nil
	}
}

func dial(t *testing.T, listener net.Listener) net.Conn {
	t.Helper()

	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", listener.Addr().String())
	if err != nil || conn == nil {
		panic(err) // t.Fatal doesn't end the flow for nilaway.
	}

	t.Cleanup(func() { _ = conn.Close() })

	err = conn.SetDeadline(time.Now().Add(health.Timeout + patience))
	if err != nil {
		t.Fatal(err)
	}

	return conn
}

func write(t *testing.T, conn net.Conn, text string) {
	t.Helper()

	_, err := io.WriteString(conn, text)
	if err != nil {
		t.Fatal(err)
	}
}

// answer is what the listener sent back.
type answer struct {
	status int
	header http.Header
	body   string
}

// exchange writes a request as it is, so that no client cleans its path, and returns the
// answer.
func exchange(t *testing.T, listener net.Listener, line, headers string) answer {
	t.Helper()

	conn := dial(t, listener)
	write(t, conn, line+" HTTP/1.1\r\n"+headers+"Connection: close\r\n\r\n")

	method, _, _ := strings.Cut(line, " ")

	// Only its method counts: the answer to HEAD has no body.
	sent, err := http.NewRequestWithContext(t.Context(), method, origin, nil)
	if err != nil {
		t.Fatal(err)
	}

	response, err := http.ReadResponse(bufio.NewReader(conn), sent)
	if err != nil || response == nil {
		panic(err) // t.Fatal doesn't end the flow for nilaway.
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	return answer{response.StatusCode, response.Header, string(body)}
}

// closed fails the test unless listener takes no more connections.
func closed(t *testing.T, listener net.Listener) {
	t.Helper()

	tcp, ok := listener.(*net.TCPListener)
	if !ok {
		t.Fatalf("not a TCP listener: %T", listener)
	}

	// An open listener then ends the wait, and fails the check below.
	_ = tcp.SetDeadline(time.Now().Add(time.Second))

	conn, err := tcp.Accept()
	if err == nil {
		_ = conn.Close()
	}

	if !errors.Is(err, net.ErrClosed) {
		t.Errorf("the listener on %s is open: %v", listener.Addr(), err)
	}
}
