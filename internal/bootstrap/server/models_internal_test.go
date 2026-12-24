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

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// waitGone waits until the socket is gone, and expects this many saved values then.
func waitGone(t *testing.T, socket string, values port.SecretValueStore, count int) {
	t.Helper()

	for _, err := os.Lstat(socket); err == nil; _, err = os.Lstat(socket) {
		<-time.After(10 * time.Millisecond)
	}

	keys, err := values.List(t.Context(), "")
	if err != nil || len(keys) != count {
		t.Errorf("without the socket: values %v, %v, want %d", keys, err, count)
	}
}

// standIn is a model provider. Between the two pieces of an answer, it waits for the
// channel that it returns.
func standIn(t *testing.T) (chan<- struct{}, llmupstream.Dial, *x509.CertPool) {
	t.Helper()

	next := make(chan struct{})

	var template x509.Certificate

	template.DNSNames, template.NotAfter = []string{"api.anthropic.com"}, time.Now().Add(time.Hour)

	key, keyErr := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, key.Public(), key)
	requireOK(t, errors.Join(keyErr, err))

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
	server.TLS.Certificates = make([]tls.Certificate, 1)
	pair := &server.TLS.Certificates[0]
	pair.Certificate, pair.PrivateKey = [][]byte{der}, key

	server.StartTLS()
	t.Cleanup(server.Close)

	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())

	return next, func(ctx context.Context, network, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, server.Listener.Addr().String())
	}, roots
}

// supervisor returns what sends a workload's request over the socket and returns the
// answer, once its status and first bytes are the wanted ones.
func supervisor(t *testing.T, socket string) func(status int, start string) io.Reader {
	t.Helper()

	link := llmlink.New(func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, unixNetwork, socket)
	}, "workload", "claude-code:try")

	return func(status int, start string) io.Reader {
		t.Helper()

		message := "POST /v1/messages?beta=true HTTP/1.1\r\nHost: llm.afakt.internal\r\nContent-Length: 2\r\n" +
			"Authorization: Bearer placeholder\r\nAnthropic-Beta: oauth-2025-04-20\r\n\r\n{}"
		answer, err := link.Send(t.Context(), "llm.afakt.internal", strings.NewReader(message))
		requireOK(t, err)
		t.Cleanup(func() { _ = answer.Body.Close() })

		got := make([]byte, len(start))

		_, err = io.ReadFull(answer.Body, got)
		if err != nil || answer.Status != status || string(got) != start {
			t.Fatalf("got %d %q, %v, want %d %q", answer.Status, got, err, status, start)
		}

		return answer.Body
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

// The whole way, from a supervisor's request to the provider, and a stop during a save.
func TestModelRequests(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	state, values := stateFolder(t), slowStore{secretstoretest.NewFake(0), make(chan struct{})}
	link, kept := filepath.Join(state, "link.sock"), filepath.Join(state, "kept")
	createProfile(t, state, values.Fake)

	next, dial, roots := standIn(t)
	ask := supervisor(t, link)
	send, stop := startSignIns(t, &logs, state, values, func(string) {}, dial, roots)

	var together [16]io.Reader
	for index := range together {
		together[index] = ask(http.StatusOK, "one ")
	}

	_, busy := send("GET /api/v1/server", "")
	if !strings.Contains(busy, `"requests":16,`) {
		t.Errorf("the status during 16 answers: %s", busy)
	}

	finish(t, next, together[:]...)

	cut, stopped := ask(http.StatusOK, "one "), make(chan error, 1)

	requireOK(t, os.Link(link, kept))

	go send(createRoute, signIn())

	<-values.started

	go func() { stopped <- stop() }()

	// The answer breaks off and the socket goes away while the save still waits.
	_, cutErr := io.ReadAll(cut)

	waitGone(t, link, values, 1)

	<-stopped //nolint:errcheck // The save outlasts the time for requests, as in TestStopWaitsForSave.

	// The next server finds the socket file as a killed one leaves it.
	requireOK(t, os.Rename(kept, link))

	slow := slowStore{values.Fake, make(chan struct{})}
	send, stop = startSignIns(t, &logs, state, slow, func(string) {}, dial, roots)

	go send(createRoute, strings.Replace(signIn(), "claude", "other", 1))

	<-slow.started
	// Both use one secrets service, so the first load waits for the save.
	finish(t, next, ask(http.StatusOK, "one "))

	keys, _ := slow.List(t.Context(), "")

	_, list := send("GET /api/v1/secrets", "")

	requireOK(t, stop())

	if cutErr == nil || len(keys) != 3 || !strings.Contains(list, `"name":"claude"`) ||
		!strings.Contains(logs.String(), "outcome=cancelled") ||
		strings.Contains(logs.String(), routeValue) {
		t.Errorf("the cut: %v, then values %v, list %s, log %s", cutErr, keys, list, &logs)
	}
}

// A restart that waits for the server's work also waits for the answers of models.
func TestModelRequestsCount(t *testing.T) {
	t.Parallel()

	var requests httpapi.Requests

	log, state, values := slog.Default(), stateFolder(t), secretstoretest.NewFake(0)
	createProfile(t, state, values)

	store, err := openStore(t.Context(), state)
	requireOK(t, err)

	defer func() { requireOK(t, store.Close()) }()

	next, dial, roots := standIn(t)
	service := secrets.New(store, values, store, &fakeLock{nil}, log, defaultDeployment)
	cfg := listenerConfig("127.0.0.1", "")
	cfg.Folders.Link = filepath.Join(state, "link.sock")

	gateway := newGateway(log, store, service, dial, roots)
	defer startModels(t.Context(), log, cfg, gateway, &requests)()

	ask := supervisor(t, cfg.Folders.Link)
	answer := ask(http.StatusOK, "one ")
	during := requests.Running()

	finish(t, next, answer)

	if after := requests.Running(); during != 1 || after != 0 {
		t.Errorf("%d requests during the answer and %d after it, want 1 and 0", during, after)
	}

	requests.Drain(func() {})
	close(next) // The provider would answer at once.
	ask(http.StatusServiceUnavailable, "the server is about to stop")
}

// A server that can't listen also closes link.sock before it waits for a save.
func TestFailureDuringSave(t *testing.T) {
	t.Parallel()

	var listen net.ListenConfig

	var request secrets.NewSecret

	state, values := stateFolder(t), slowStore{secretstoretest.NewFake(0), make(chan struct{})}
	ctx, log, link := t.Context(), slog.Default(), filepath.Join(state, "link.sock")
	store, err := openStore(ctx, state)
	requireOK(t, err)

	cfg := listenerConfig("127.0.0.1", filepath.Join(state, "taken"))
	cfg.Folders.Store, cfg.Folders.Link = state, link

	taken, err := listen.Listen(ctx, unixNetwork, cfg.Server.Socket)
	if taken == nil {
		t.Fatal(err)

		return
	}

	service := secrets.New(store, values, store, &fakeLock{nil}, log, defaultDeployment)
	//nolint:exhaustive // As in secretProviders.
	claude := map[secret.Type]port.SecretProvider{secret.ClaudeCodeOAuthToken: fakeClaude(nil)}
	creator := secrets.NewCreator(service, claude, signInHomes(ctx, log, cfg))
	gateway := newGateway(log, store, service, dialPublic, nil)

	request.Record.Name, request.Record.Type = "claude", secret.ClaudeCodeOAuthToken
	request.Record.ProjectID, request.Actor, request.SkipCheck = defaultProject, "tester", true
	request.Value = port.NewSecretValue([]byte(routeValue))
	saved, done := make(chan error, 1), make(chan error, 1)

	go func() { _, err := creator.Create(ctx, request); saved <- err }()

	<-values.started

	go func() { done <- runServer(ctx, log, cfg, store, nil, service, creator, gateway) }()

	// The server looks for a program behind its path once link.sock is open.
	_, err = taken.Accept()
	requireOK(t, err)
	waitGone(t, link, values, 0)

	err = <-done
	if err == nil || !strings.Contains(err.Error(), "a program answers") {
		t.Errorf("a taken socket: %v", err)
	}

	waitGone(t, link, values, 1)

	requireOK(t, errors.Join(<-saved, store.Close()))
}

// The API works without the model listener.
func TestNoModels(t *testing.T) {
	t.Parallel()

	socket := filepath.Join(socketFolder(t), "link.sock")

	// TestPooledStart has the server without a lock.
	for name, test := range map[string]struct {
		link, api, warning string
		binds              int // How many of the config's.
	}{
		"long path":    {"/" + strings.Repeat("s", 108), "", "exceeds", 2},
		"no folder":    {"/dev/null/run/link.sock", "", "not a directory", 2},
		"API's socket": {socket, filepath.Dir(socket) + "/LINK.sock", "same path", 2},
		"no Unix":      {socket, "", "", 1},
	} {
		var logs bytes.Buffer

		log := slog.New(slog.NewTextHandler(&logs, nil))
		cfg := listenerConfig("127.0.0.1", test.api)
		cfg.Folders.Link = test.link
		cfg.Server.UnauthenticatedBinds = cfg.Server.UnauthenticatedBinds[:test.binds]

		gateway := newGateway(log, sqlite.Store{}, nil, dialPublic, nil)
		stop := startModels(t.Context(), log, cfg, gateway, new(httpapi.Requests))

		_, err := os.Lstat(test.link)
		if err == nil || !strings.Contains(logs.String(), test.warning) ||
			(logs.Len() == 0) != (test.warning == "") {
			t.Errorf("%s: socket %v, log %q, want %q", name, err, &logs, test.warning)
		}

		checkListeners(t, cfg, 1+min(len(test.api), 1))
		stop()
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
