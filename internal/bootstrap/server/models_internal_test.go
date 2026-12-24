// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
)

// modelLog tells when the model listener is ready. It writes a line about models
// late, and only if the server still has its database then.
type modelLog struct {
	slog.Handler

	t         *testing.T
	database  string
	listening chan struct{}
}

func (l modelLog) WithAttrs([]slog.Attr) slog.Handler { return l }

func (l modelLog) Handle(ctx context.Context, record slog.Record) error {
	ready := record.Message == "listening for supervisors"
	if ready || record.Message == "model request" {
		<-time.After(100 * time.Millisecond)

		_, err := sqlite.LockServer(l.database)
		if !errors.Is(err, port.ErrServerRunning) {
			l.t.Errorf("%s: the server gave up its database: %v", record.Message, err)
		}
	}

	if ready {
		l.listening <- struct{}{}
	}

	return l.Handler.Handle(ctx, record) //nolint:wrapcheck // A test's handler.
}

// standIn is a model provider. Between the two pieces of an answer, it waits for the
// channel that it returns.
func standIn(t *testing.T) (chan<- struct{}, llmupstream.Dial, *x509.CertPool) {
	t.Helper()

	next := make(chan struct{})

	var template x509.Certificate

	template.DNSNames = []string{"api.anthropic.com"}
	template.NotBefore, template.NotAfter = time.Now(), time.Now().Add(time.Hour)

	key, keyErr := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, key.Public(), key)
	requireOK(t, errors.Join(keyErr, err))

	var pair tls.Certificate

	pair.Certificate, pair.PrivateKey = [][]byte{der}, key

	answer := func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer "+routeValue {
			t.Error("the provider didn't get the secret")
		}

		_, _ = io.WriteString(writer, "one ")
		_ = http.NewResponseController(writer).Flush()

		select {
		case <-next:
			_, _ = io.WriteString(writer, "two")
		case <-request.Context().Done():
		}
	}

	server := httptest.NewUnstartedServer(http.HandlerFunc(answer))
	server.TLS = new(tls.Config)
	server.TLS.Certificates = []tls.Certificate{pair}
	server.StartTLS()
	t.Cleanup(server.Close)

	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())

	return next, func(ctx context.Context, network, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, server.Listener.Addr().String())
	}, roots
}

// harness returns what sends a model request from a workload and returns the answer,
// once its status and first bytes are the wanted ones.
func harness(t *testing.T, socket string) func(status int, start string) io.Reader {
	t.Helper()

	link := llmlink.New(func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, unixNetwork, socket)
	}, "workload", "claude-code:try")

	authority, err := llmproxy.NewCA()
	if authority == nil {
		t.Fatal(err)

		return nil
	}

	proxy, err := llmproxy.New(authority, link)
	if proxy == nil {
		t.Fatal(err)

		return nil
	}

	go proxy.Run(t.Context())

	var transport http.Transport

	transport.DisableCompression, transport.TLSClientConfig = true, new(tls.Config)
	transport.TLSClientConfig.RootCAs = x509.NewCertPool()
	transport.TLSClientConfig.RootCAs.AppendCertsFromPEM(authority.CertificatePEM())
	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return proxy.Connect(ctx, llmproxy.Name, 443)
	}

	return func(status int, start string) io.Reader {
		t.Helper()

		request, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
			"https://"+llmproxy.Name+"/v1/messages?beta=true", strings.NewReader("{}"))
		requireOK(t, err)
		request.Header.Set("Authorization", "Bearer placeholder")
		request.Header.Set("Anthropic-Beta", "oauth-2025-04-20")

		response, err := transport.RoundTrip(request)
		requireOK(t, err)
		t.Cleanup(func() { _ = response.Body.Close() })

		got := make([]byte, len(start))

		_, err = io.ReadFull(response.Body, got)
		if err != nil || response.StatusCode != status || string(got) != start {
			t.Fatalf("got %d %q, %v, want %d %q", response.StatusCode, got, err, status, start)
		}

		return response.Body
	}
}

// finish lets the provider end these answers, and reads the rest of each.
func finish(t *testing.T, next chan<- struct{}, answers ...io.Reader) {
	t.Helper()

	for range answers {
		next <- struct{}{}
	}

	for _, answer := range answers {
		rest, err := io.ReadAll(answer)
		if err != nil || string(rest) != "two" {
			t.Errorf("the rest is %q, %v", rest, err)
		}
	}
}

// createProfile makes claude-code:try in the database that the server opens later.
func createProfile(t *testing.T, folder string, values port.SecretValueStore) {
	t.Helper()

	store, err := openStore(t.Context(), folder)
	requireOK(t, err)

	service := secrets.New(store, values, store, &fakeLock{nil}, slog.Default(), defaultDeployment)
	_, err = llmprofiles.New(store, store, service).Create(t.Context(), defaultProject,
		"claude-code", "try", createSecrets(t, service, "model")["model"])
	requireOK(t, errors.Join(err, store.Close()))
}

// The whole way, from an agent's TLS connection to the provider.
func TestModelRequests(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Keeps the socket's path short.

	folder, values, logs := t.TempDir(), secretstoretest.NewFake(0), new(bytes.Buffer)
	createProfile(t, folder, values)

	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store, cfg.Folders.Link = folder, filepath.Join(folder, "link.sock")
	listening := make(chan struct{}, 1)
	log := slog.New(modelLog{slog.NewTextHandler(logs, nil), t, folder + "/server.db", listening})

	next, dial, roots := standIn(t)
	start := func() func() {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)

		go func() { done <- run(ctx, log, cfg, values, nil, dial, roots) }()

		<-listening

		return func() { cancel(); requireOK(t, <-done) }
	}
	ask := harness(t, cfg.Folders.Link)

	stop := start()
	// A connection that closes early frees its place late, so read this to its end.
	finish(t, next, ask(http.StatusOK, "one "))

	var together [16]io.Reader
	for index := range together {
		together[index] = ask(http.StatusOK, "one ")
	}

	finish(t, next, together[:]...)

	cut, kept := ask(http.StatusOK, "one "), filepath.Join(folder, "kept")
	requireOK(t, os.Link(cfg.Folders.Link, kept))
	stop()

	rest, err := io.ReadAll(cut)
	if err == nil {
		t.Errorf("a cut answer looks complete: %q", rest)
	}

	ask(http.StatusServiceUnavailable, `{"type":"error"`)
	// The next server finds the socket file as a killed one leaves it.
	requireOK(t, os.Rename(kept, cfg.Folders.Link))

	stop = start()

	finish(t, next, ask(http.StatusOK, "one "))
	stop()

	// The API can't listen, which ends the server while the model listener runs.
	cfg.Server.Socket = filepath.Join(folder, "missing", "api.sock")

	err = run(t.Context(), log, cfg, values, nil, dial, roots)
	_, gone := os.Lstat(cfg.Folders.Link)

	if !errors.Is(err, os.ErrNotExist) || !errors.Is(gone, os.ErrNotExist) || len(listening) != 1 ||
		!strings.Contains(logs.String(), "outcome=cancelled") ||
		strings.Contains(logs.String(), routeValue) {
		t.Errorf("a failed start: %v, then %v, log %s", err, gone, logs)
	}
}

// The API works without the model listener.
func TestNoModels(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Keeps the sockets' paths short.

	folder := t.TempDir()
	socket, file := filepath.Join(folder, "link.sock"), filepath.Join(folder, "file")
	requireOK(t, os.WriteFile(file, nil, 0o600))

	for name, test := range map[string]struct {
		link, api, warning string
		binds              int // How many of the config's.
	}{
		"no path":      {"", "", "", 2},
		"long path":    {"/" + strings.Repeat("s", 108), "", "exceeds", 2},
		"no folder":    {file + "/run/link.sock", "", "not a directory", 2},
		"API's socket": {socket, filepath.Join(folder, "LINK.sock"), "same path", 2},
		"no Unix":      {socket, "", "", 1},
		"no lock":      {socket, "", "", 2},
	} {
		var logs bytes.Buffer

		log := slog.New(slog.NewTextHandler(&logs, nil))
		cfg := listenerConfig("127.0.0.1", test.api)
		cfg.Folders.Link = test.link
		cfg.Server.UnauthenticatedBinds = cfg.Server.UnauthenticatedBinds[:test.binds]

		gateway := newGateway(log, sqlite.Store{}, nil, dialPublic, nil)
		if name == "no lock" {
			gateway = nil
		}

		stop := startModels(t.Context(), log, cfg, gateway)

		_, err := os.Lstat(test.link)
		if err == nil || !strings.Contains(logs.String(), test.warning) ||
			(logs.Len() == 0) != (test.warning == "") {
			t.Errorf("%s: socket %v, log %q, want %q", name, err, &logs, test.warning)
		}

		checkListeners(t, cfg, 1+min(len(test.api), 1))
		stop()
	}

	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Store = file

	err := Run(t.Context(), slog.New(slog.DiscardHandler), cfg)
	if err == nil || !strings.Contains(err.Error(), "create workload state") {
		t.Errorf("a file in place of the database's folder: %v", err)
	}
}

func TestDialPublic(t *testing.T) {
	t.Parallel()

	for _, address := range []string{"no-port", "127.0.0.1:https", "127.0.0.1:443"} {
		_, err := dialPublic(t.Context(), "tcp", address)
		if err == nil || errors.Is(err, egress.ErrDenied) != strings.HasSuffix(address, ":443") {
			t.Errorf("%s: %v", address, err)
		}
	}
}
