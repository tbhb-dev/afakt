// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

const (
	reportRoute = "POST /v1/reports"
	statusRoute = "GET /api/status"
	slowRoute   = "GET /api/status/slow"
)

// A worker that reports without a gap doesn't hold up the end, and neither does a status
// request or a stranger on an open route. After Drain closes admission, a report on the open
// connection gets 503 and saves nothing, and a status request still gets its answer, until
// the server stops.
func TestReportDrain(t *testing.T) {
	t.Parallel()

	report, open, status, requests := newHeld(), newHeld(), newHeld(), new(Requests)
	mux := routes(new(atomic.Int32), statusRoute)
	mux.Handle(reportRoute, report)
	mux.Handle(slowRoute, status)
	mux.Handle(openRoute, open)

	server := start(t, mux, Options{
		Requests: requests, Open: []string{openRoute}, Uncounted: []string{reportRoute},
		WhileDraining: []string{statusRoute, slowRoute},
	})
	conn := dial(t, "unix", server.socket)
	first := later(conn, reportRoute)
	slow := later(dial(t, "unix", server.socket), slowRoute)
	stranger := later(dial(t, "tcp", server.tcp), openRoute)

	<-report.began
	<-status.began
	<-open.began

	drained := false

	// As a program does it, the function that Drain calls ends Run.
	requests.Drain(func() {
		drained = true

		close(report.release)
		checkDrained(t, server, conn, first)
		server.stop()
	})

	if !drained {
		t.Fatal("a report, a status request, or a stranger's request holds up the drain")
	}

	refusing(t, server)

	stopped := ask(t, "unix", server.socket, statusRoute, "")
	if stopped.status != http.StatusServiceUnavailable {
		t.Errorf("the status after the stop: %d %s %v", stopped.status, stopped.body, stopped.err)
	}

	close(status.release)
	close(open.release)

	for name, answered := range map[string]<-chan reply{"status": slow, "stranger": stranger} {
		if got := <-answered; got.status != http.StatusCreated {
			t.Errorf("running at the stop, %s: %d %v", name, got.status, got.err)
		}
	}

	requireOK(t, server.wait(t))

	if saves := report.saves.Load(); saves != 1 {
		t.Errorf("%d saves", saves)
	}
}

// checkDrained looks at the server while admission is closed and nothing has asked it to
// stop yet. first is the answer to the report that has been open on conn.
func checkDrained(t *testing.T, server running, conn net.Conn, first <-chan reply) {
	t.Helper()

	got := <-first
	next := send(conn, reportRoute, "", "Content-Length: 0")
	asked := ask(t, "unix", server.socket, statusRoute, "")

	if got.status != http.StatusCreated || next.status != http.StatusServiceUnavailable ||
		!strings.Contains(next.body, `"code":"ServerStopping"`) {
		t.Errorf("reports: %d, then %d %s %v", got.status, next.status, next.body, next.err)
	}

	if asked.status != http.StatusOK {
		t.Errorf("the status after the drain: %d %s %v", asked.status, asked.body, asked.err)
	}
}

// Liveness: an open report that waits for Stopping ends when the stop begins, and gets its
// answer, so that the server ends without an error.
func TestStopEndsWait(t *testing.T) {
	t.Parallel()

	began, requests := make(chan struct{}), new(Requests)
	mux := http.NewServeMux()
	mux.HandleFunc(reportRoute, func(writer http.ResponseWriter, request *http.Request) {
		close(began)

		select {
		case <-Stopping(request.Context()):
			_, _ = io.WriteString(writer, "nothing to say")
		case <-request.Context().Done():
		}
	})

	server := start(t, mux, Options{
		Requests: requests, Uncounted: []string{reportRoute}, StopLimit: limit / 2,
	})
	answered := later(dial(t, "unix", server.socket), reportRoute)

	<-began

	requests.Drain(server.stop)

	requireOK(t, server.wait(t))

	if got := <-answered; got.status != http.StatusOK || got.body != "nothing to say" {
		t.Errorf("the report: %d %q %v", got.status, got.body, got.err)
	}
}

// Safety: a save that has begun when the stop begins isn't cut off.
func TestStopKeepsSave(t *testing.T) {
	t.Parallel()

	began, finish := make(chan struct{}), make(chan struct{})
	saved := make(chan error, 1) // What the request's context says at the end of the save.
	mux := http.NewServeMux()
	mux.HandleFunc(reportRoute, func(writer http.ResponseWriter, request *http.Request) {
		close(began)

		<-Stopping(request.Context()) // So the stop begins in the middle of the save.
		<-finish

		saved <- request.Context().Err()

		writer.WriteHeader(http.StatusCreated)
	})

	server := start(t, mux, Options{Uncounted: []string{reportRoute}})
	answered := later(dial(t, "unix", server.socket), reportRoute)

	<-began

	server.stop()
	refusing(t, server)
	close(finish)

	if got := <-answered; got.status != http.StatusCreated {
		t.Errorf("the report: %d %v", got.status, got.err)
	}

	err := <-saved
	if err != nil {
		t.Errorf("the request's context during the save: %v", err)
	}

	requireOK(t, server.wait(t))
}

// After Drain has closed admission, a route in WhileDraining answers, and an uncounted or a
// counted one gets 503 without its handler.
func TestRoutesAfterDrain(t *testing.T) {
	t.Parallel()

	requests, calls := new(Requests), new(atomic.Int32)
	mux := routes(calls, statusRoute, reportRoute, "GET /api/counted")

	server := start(t, mux, Options{
		Requests: requests, Uncounted: []string{reportRoute},
		WhileDraining: []string{statusRoute},
	})

	requests.Drain(func() {})

	for line, want := range map[string]int{
		statusRoute: http.StatusOK, reportRoute: http.StatusServiceUnavailable,
		"GET /api/counted": http.StatusServiceUnavailable,
	} {
		if got := ask(t, "unix", server.socket, line, ""); got.status != want {
			t.Errorf("after the drain, %s: %d %v, want %d", line, got.status, got.err, want)
		}
	}

	if got := calls.Load(); got != 1 {
		t.Errorf("%d handlers ran", got)
	}

	server.stop()
	requireOK(t, server.wait(t))
}

// A route can't be of both kinds.
func TestTwoKinds(t *testing.T) {
	t.Parallel()

	server := newServer(routes(new(atomic.Int32), statusRoute), Options{
		Addresses: []string{loopback}, Uncounted: []string{statusRoute},
		WhileDraining: []string{statusRoute},
	})

	err := server.Start(t.Context())
	if !errors.Is(err, errTwoKinds) || !strings.Contains(err.Error(), statusRoute) {
		t.Errorf("Start: %v", err)
	}
}
