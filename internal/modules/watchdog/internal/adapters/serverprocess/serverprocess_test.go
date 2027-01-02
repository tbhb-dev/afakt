// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverprocess_test

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/watchdog/internal/adapters/serverprocess"
)

// serve returns a server whose /healthz runs handle. Its other pages are healthy.
func serve(t *testing.T, handle http.HandlerFunc) (*httptest.Server, netip.AddrPort) {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handle)
	mux.HandleFunc("GET /healthy", answer(`{"pid":7}`))

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return server, netip.MustParseAddrPort(server.Listener.Addr().String())
}

func answer(text string) http.HandlerFunc {
	return func(writer http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(writer, text) }
}

func expect(t *testing.T, address netip.AddrPort, wantPID int, wantClosed bool) {
	t.Helper()

	pid, closed := serverprocess.New(address).Ask(t.Context())
	if pid != wantPID || closed != wantClosed {
		t.Errorf("process %d, closed %t, want %d and %t", pid, closed, wantPID, wantClosed)
	}
}

var _ error = (*os.SyscallError)(nil)

func expectRefused(t *testing.T, peer netip.AddrPort) {
	t.Helper()

	// Keep the source port of a live connection reserved. A fresh dial to that
	// port is refused because there is no listener and its peer is different.
	var dialer net.Dialer

	dialer.LocalAddr = net.TCPAddrFromAddrPort(netip.AddrPortFrom(peer.Addr(), 0))

	held, err := dialer.DialContext(t.Context(), "tcp", peer.String())
	if err != nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = held.Close() }()

	address := netip.MustParseAddrPort(held.LocalAddr().String())
	dialer.LocalAddr = held.LocalAddr()

	competitor, err := dialer.DialContext(t.Context(), "tcp", peer.String())
	if err == nil {
		_ = competitor.Close()

		t.Fatalf("competing socket bound to reserved address %s", address)
	}

	bindErr, ok := errors.AsType[*os.SyscallError](err)
	if !ok || bindErr.Syscall != "bind" {
		t.Fatalf("competing socket on %s: want a bind failure, got %v", address, err)
	}

	expect(t, address, 0, true)
}

func TestAsk(t *testing.T) {
	t.Parallel()

	_, works := serve(t, answer(`{"status":"ok","pid":7}`))
	expect(t, works, 7, false)

	// A newer server can send a field that this one doesn't know.
	_, newer := serve(t, answer(`{"mode":"safe","status":"ok","pid":7}`))
	expect(t, newer, 7, false)

	// Only a 200 that names a process within the first 4 KiB counts as an answer.
	for _, wrong := range []http.HandlerFunc{
		answer(`{"pid":-7}`), answer(`{"pid":0}`), answer(`{"up":true}`),
		answer(strings.Repeat(" ", 4<<10) + `{"pid":7}`),
		func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(writer, `{"pid":7}`)
		},
		func(writer http.ResponseWriter, _ *http.Request) {
			writer.Header().Set("Location", "/healthy")
			writer.WriteHeader(http.StatusFound)
			_, _ = io.WriteString(writer, `{"pid":7}`)
		},
	} {
		_, address := serve(t, wrong)
		expect(t, address, 0, false)
	}

	expectRefused(t, works)
}

// It sets the proxy, so it can't run beside other tests.
func TestNoProxyDeadlineAndTrailingData(t *testing.T) {
	proxy, _ := serve(t, answer(`{"pid":8}`))
	t.Setenv("HTTP_PROXY", proxy.URL)

	// Go never uses a proxy for 127.0.0.1. It does for 0.0.0.0, which also reaches this
	// computer.
	_, address := serve(t, answer(`{"pid":7} and more`))
	expect(t, netip.AddrPortFrom(netip.IPv4Unspecified(), address.Port()), 7, false)

	_, silent := serve(t, func(_ http.ResponseWriter, request *http.Request) {
		<-request.Context().Done()
	})

	start := time.Now()

	expect(t, silent, 0, false)

	// A busy computer can take longer, but never less.
	if took := time.Since(start); took < 5*time.Second || took > 30*time.Second {
		t.Errorf("a server that doesn't answer took %v", took)
	}
}

func TestProcess(t *testing.T) {
	t.Parallel()

	var server serverprocess.Server

	self, err := server.Identity(t.Context(), os.Getpid())
	if err != nil || self == "" || server.Paused(t.Context(), os.Getpid()) {
		t.Errorf("this process has the identity %q: %v", self, err)
	}

	none, err := server.Identity(t.Context(), 0)
	if err == nil {
		t.Errorf("no process has the identity %q", none)
	}
}

func TestPaused(t *testing.T) {
	t.Parallel()

	child := exec.CommandContext(t.Context(), "sleep", "60")

	err := child.Start()
	if err != nil {
		t.Skip(err) // Windows doesn't have these programs.
	}

	// The test's context ends first, which kills the process.
	t.Cleanup(func() { _ = child.Wait() })

	//nolint:gosec // The number belongs to this test's own child.
	err = exec.CommandContext(t.Context(), "kill", "-STOP", strconv.Itoa(child.Process.Pid)).Run()
	if err != nil {
		t.Fatal(err)
	}

	var server serverprocess.Server

	for range 100 { // The system may stop it a moment after the signal.
		if server.Paused(t.Context(), child.Process.Pid) {
			return
		}

		<-time.After(10 * time.Millisecond)
	}

	t.Error("a process that a signal stopped doesn't count as paused")
}
