// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpserver

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

type boundKey struct{} // Marks the context of a bound request.

const (
	boundRoute = "GET /held"
	panicRoute = "GET /panic"
)

// holding is a Caller that binds each request to a context of its own, and holds a count
// for it until Release.
func holding(held *atomic.Int32) func(*http.Request) (Caller, error) {
	return func(request *http.Request) (Caller, error) {
		held.Add(1)

		ctx := context.WithValue(request.Context(), boundKey{}, "bound")

		return Caller{
			ID: "the-caller", Bound: request.WithContext(ctx),
			Release: func() { held.Add(-1) },
		}, nil
	}
}

// Never: a handler that goes on without the request that Options.Caller bound, or a hold
// that ends before the handler does, or that stays after it.
func TestBoundRequest(t *testing.T) {
	t.Parallel()

	var held atomic.Int32

	seen := make(chan string, 1)
	mux := http.NewServeMux()
	mux.HandleFunc(boundRoute, func(_ http.ResponseWriter, request *http.Request) {
		caller, known := CallerFrom(request.Context())
		seen <- fmt.Sprint(request.Context().Value(boundKey{}), " ", caller.ID, " ", known,
			" ", held.Load())
	})
	server := start(t, mux, Options{Caller: holding(&held)})

	got := ask(t, "unix", server.socket, boundRoute, "")
	if got.status != http.StatusOK {
		t.Fatalf("got %d %q %v", got.status, got.body, got.err)
	}

	if in := <-seen; in != "bound the-caller true 1" {
		t.Errorf("the handler saw %q", in)
	}

	if now := held.Load(); now != 0 {
		t.Errorf("%d holds after the request", now)
	}
}

// Never: a hold that stays because the request didn't reach a handler, or because the
// handler panicked.
func TestReleaseEachWay(t *testing.T) {
	t.Parallel()

	var (
		held, calls atomic.Int32
		requests    Requests
	)

	mux := routes(&calls, boundRoute)
	mux.HandleFunc(panicRoute, func(http.ResponseWriter, *http.Request) { panic(secret) })
	server := start(t, mux, Options{
		Caller: holding(&held), BodyLimits: map[string]int64{boundRoute: 1}, Requests: &requests,
	})

	check := func(name, line, body string, status int) {
		t.Helper()

		got := ask(t, "unix", server.socket, line, body)
		if got.status != status {
			t.Errorf("%s: got %d %q %v, want %d", name, got.status, got.body, got.err, status)
		}

		if now := held.Load(); now != 0 {
			t.Errorf("%s: %d holds after the request", name, now)
		}
	}

	check("no such route", "GET /nowhere", "", http.StatusNotFound)
	check("too long a body", boundRoute, "xx", http.StatusRequestEntityTooLarge)
	check("a panic", panicRoute, "", http.StatusInternalServerError)
	requests.Drain(func() {})
	check("no admission", boundRoute, "", http.StatusServiceUnavailable)

	if ran := calls.Load(); ran != 0 {
		t.Errorf("%d requests reached the handler", ran)
	}
}

// ownRefusalError is a refusal that writes its own answer.
type ownRefusalError struct{}

func (ownRefusalError) Error() string { return "made-up refusal" }

func (ownRefusalError) ServeHTTP(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Afakt-Test", "own")
	writer.WriteHeader(http.StatusUnauthorized)
	_, _ = io.WriteString(writer, "in its own words")
}

// A refusal that is an http.Handler writes its own answer, also when it's wrapped. No
// handler of the route runs, and the log has no failure of the server.
func TestOwnRefusal(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	server := start(t, routes(&calls, boundRoute), Options{
		Caller: func(*http.Request) (Caller, error) {
			return Caller{}, fmt.Errorf("check the caller: %w", ownRefusalError{})
		},
	})

	got := ask(t, "unix", server.socket, boundRoute, "")
	if got.status != http.StatusUnauthorized || got.body != "in its own words" ||
		got.header.Get("Afakt-Test") != "own" || !got.close {
		t.Errorf("got %d %q %v, close %t", got.status, got.body, got.err, got.close)
	}

	if ran, log := calls.Load(), server.log.String(); ran != 0 ||
		strings.Contains(log, "level=ERROR") {
		t.Errorf("%d requests reached the handler, and the log has %s", ran, log)
	}
}
