// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverprocess_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/serverprocess"
)

// serve returns a server whose /healthz runs handle.
func serve(t *testing.T, handle http.HandlerFunc) (*httptest.Server, netip.AddrPort) {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handle)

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

func TestAsk(t *testing.T) {
	t.Parallel()

	_, works := serve(t, answer(`{"status":"ok","pid":7}`))
	expect(t, works, 7, false)

	_, impossible := serve(t, answer(`{"pid":-7}`))
	expect(t, impossible, 0, false)

	server, closed := serve(t, answer(`{"pid":7}`))
	server.Close()
	expect(t, closed, 0, true)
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
