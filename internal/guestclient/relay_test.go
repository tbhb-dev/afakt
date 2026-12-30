// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestclient_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// behind serves the relay of session, and returns the address of the socket.
func behind(t *testing.T, session *guestclient.Session) string {
	t.Helper()

	var (
		config    net.ListenConfig
		protocols http.Protocols
	)

	socket, err := shortPath()
	if err != nil {
		t.Fatal(err)
	}

	listener, err := config.Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}

	protocols.SetUnencryptedHTTP2(true)

	server := new(http.Server)
	server.Handler, server.Protocols = session.Relay(), &protocols

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(func() { _ = server.Close() })

	return socket
}

// through is the session of another program, which reaches the guest through the relay of session.
func through(t *testing.T, session *guestclient.Session) *guestclient.Session {
	t.Helper()

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), "unix", behind(t, session))
	if err != nil {
		t.Fatal(err)
	}

	far, err := guestclient.ConnectPlain(t.Context(), conn)
	if err != nil || far == nil {
		t.Fatal(err)

		return new(guestclient.Session) // nilaway doesn't know that Fatal stops the test.
	}

	t.Cleanup(func() { _ = far.Close() })

	return far
}

// linked is [dialed], which fails the test without a session.
func linked(t *testing.T, fake *fakeGuest) (*guestclient.Session, <-chan error) {
	t.Helper()

	session, served := dialed(t, fake)
	if session == nil {
		t.Fatal("no session")

		return new(guestclient.Session), served
	}

	return session, served
}

// Everything that the supervisor does with a guest works through the relay, streams included.
func TestRelayCarriesAnOrdinaryUse(t *testing.T) {
	t.Parallel()

	fake := newFake()

	session, served := linked(t, fake)
	far := through(t, session)

	onlyBounded(t, far)
	useContainer(t, far)
	useStreams(t, far, fake)
	useResults(t, far)

	grace := 5000

	down, err := far.ShutdownWithResponse(t.Context(), guestclient.Shutdown{GraceMs: &grace})
	ok(t, http.StatusOK, down, err)

	select {
	case err := <-served:
		if err != nil {
			t.Errorf("want a clean end after a shutdown, got %v", err)
		}
	case <-time.After(time.Minute):
		t.Fatal("the guest didn't end after its shutdown")
	}

	heardAll(t, fake)

	if fake.container.CACertificate == "" {
		t.Error("the guest did not receive the workload authority")
	}
}

// A refusal of the guest reaches the far session as the guest gave it.
func TestRelayPassesOnARefusal(t *testing.T) {
	t.Parallel()

	session, _ := linked(t, newFake())
	far := through(t, session)

	_, err := far.Output(t.Context(), "gone", 0)

	refused, found := errors.AsType[*guestclient.GuestError](err)
	if !found || refused == nil {
		t.Fatalf("want the guest's refusal, got %v", err)

		return
	}

	if refused.Status != http.StatusNotFound || refused.Reason != "no_task" {
		t.Errorf("want 404 and no_task, got %d and %q", refused.Status, refused.Reason)
	}
}

// Safety: a stream of output that lost something gives no exit code through the relay either.
func TestRelayKeepsLostOutputLost(t *testing.T) {
	t.Parallel()

	fake := newFake()
	fake.output.end = errLog

	session, _ := linked(t, fake)
	far := through(t, session)

	fake.output.chunks <- chunk{workloads.GuestStdout, "the rest"}

	close(fake.output.chunks)
	fake.process.end(new(0))

	output, err := far.Output(t.Context(), "c1", 0)
	if err != nil || output == nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = output.Close() }()

	first, err := output.Next()
	if err != nil || string(first.Data) != "the rest" {
		t.Fatalf("got %q and %v", first.Data, err)
	}

	_, err = output.Next()
	if !errors.Is(err, guestclient.ErrOutputLost) {
		t.Errorf("want lost output, got %v", err)
	}
}

// rawClient sends any request to the relay on socket, without TLS.
func rawClient(t *testing.T, socket string) *http.Transport {
	t.Helper()

	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	transport := new(http.Transport)
	transport.Protocols = &protocols
	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		var dialer net.Dialer

		return dialer.DialContext(ctx, "unix", socket)
	}

	t.Cleanup(transport.CloseIdleConnections)

	return transport
}

// raw sends one request, and returns the status and the body of the answer.
func raw(t *testing.T, transport *http.Transport, method, path string) (int, string) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), method, "http://guest"+path, nil)
	if err != nil {
		t.Fatal(err)
	}

	response, err := transport.RoundTrip(request)
	if err != nil || response == nil {
		t.Fatal(err)

		return 0, ""
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	return response.StatusCode, string(body)
}

// Safety: a call that the client doesn't know doesn't reach the guest.
func TestRelayPassesOnNoOtherCall(t *testing.T) {
	t.Parallel()

	fake := newFake()
	session, _ := linked(t, fake)
	socket := behind(t, session)

	transport := rawClient(t, socket)
	before, _ := fake.notes()

	for method, path := range map[string]string{
		http.MethodGet:    "/v1/connections",
		http.MethodPut:    "/v1/connections/c1",
		http.MethodPost:   "/v1/health",
		http.MethodHead:   "/v1/health",
		http.MethodDelete: "/v1/anything",
		http.MethodPatch:  "/v1/tasks/c1/../../health",
	} {
		status, body := raw(t, transport, method, path)
		if status != http.StatusNotFound ||
			method != http.MethodHead && !strings.Contains(body, `"not_relayed"`) {
			t.Errorf("%s %s: got %d and %q", method, path, status, body)
		}
	}

	if after, _ := fake.notes(); len(after) != len(before) || session.Err() != nil {
		t.Errorf("the guest was asked %q, and the session says %v", after, session.Err())
	}
}

// Once the guest's session has ended, the far session hears why its call failed.
func TestRelaySaysThatTheSessionHasEnded(t *testing.T) {
	t.Parallel()

	session, _ := linked(t, newFake())
	far := through(t, session)
	_ = session.Close()

	_, err := far.HealthWithResponse(t.Context())

	refused, found := errors.AsType[*guestclient.GuestError](err)
	if !found || refused == nil || refused.Reason != "session_ended" {
		t.Errorf("want session_ended, got %v", err)
	}
}
