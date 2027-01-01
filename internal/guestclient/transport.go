// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestclient

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

var errRoute = errors.New("no limits for this request")

// shape is the form of an answer, which decides how it's bounded.
type shape int

const (
	answered shape = iota // one object with JSON, read before the caller gets it
	waits                 // one object with JSON, that comes when something ends
	nothing               // 204
	open                  // 200 without a body, which ends when the guest has taken the request's body
	lines                 // a task's events
	reports               // the reports of the programs' connections
	received              // what a program sends on a connection
	patched               // a patch
	queries               // the name lookups of the programs, with the host's answers as the request's body
)

// route is what the host allows the guest for one operation.
type route struct {
	limit time.Duration // to the headers
	shape shape
	pool  func(*Session) chan struct{} // the places that its stream takes one of
	check func([]byte) error           // of the object with JSON
	id    func(*http.Request) string   // for a call that the host cancels when it gives up
}

func routes() map[string]route {
	all := map[string]route{}
	add := func(pattern string, limit time.Duration, form shape, check func([]byte) error) {
		all[pattern] = route{limit: limit, shape: form, check: check, id: nil, pool: calls}
	}
	cancels := func(pattern string, id func(*http.Request) string) {
		known := all[pattern]
		known.id = id
		all[pattern] = known
	}

	add("GET /v1/health", quickLimit, answered, checked(validHealth, "uptime_ms"))
	add("POST /v1/hello", helloLimit, answered, checked(validHello))
	add("PUT /v1/clock", quickLimit, nothing, nil)
	add("POST /v1/containers", createLimit, answered, checked(validCreated, "applied"))
	add("POST /v1/containers/{name}/start", startLimit, answered, checked(validStarted, "started"))
	add("GET /v1/containers/{name}/exit", startLimit, waits,
		checked(validContainerExit, "reason", "finished_at_ms"))
	add("POST /v1/containers/{name}/signal", briefLimit, nothing, nil)
	add("POST /v1/execs", startLimit, answered, checked(validStarted, "started"))
	add("GET /v1/tasks/{id}/output", startLimit, lines, nil)
	add("POST /v1/tasks/{id}/input", startLimit, open, nil)
	add("POST /v1/tasks/{id}/input/end", briefLimit, nothing, nil)
	add("PUT /v1/tasks/{id}/tty-size", briefLimit, nothing, nil)
	add("POST /v1/tasks/{id}/signal", briefLimit, nothing, nil)
	add("GET /v1/tasks/{id}/exit", startLimit, waits, checked(validTaskExit))
	add("POST /v1/calls/{id}/cancel", briefLimit, nothing, nil)
	add("GET /v1/connections", startLimit, reports, nil)
	add("GET /v1/connections/{id}", startLimit, received, nil)
	add("PUT /v1/connections/{id}", startLimit, open, nil)
	add("DELETE /v1/connections/{id}", briefLimit, nothing, nil)
	add("POST /v1/dns", startLimit, queries, nil)
	add("POST /v1/workspace/hydrate", hydrateLimit, answered, checked(validHydrated))
	add("POST /v1/workspace/diff", patchLimit, patched, nil)
	add("GET /v1/transfers/{id}", briefLimit, answered,
		checked(validTransfer, "bytes", "sha256", "nested_repositories", "ignored_new_files"))
	add("POST /v1/shutdown", shutdownLimit, answered, checked(validShutdown, "saved"))

	cancels("POST /v1/execs", bodyID)
	cancels("POST /v1/workspace/diff", bodyID)

	for pattern, pool := range map[string]func(*Session) chan struct{}{
		"GET /v1/connections/{id}": func(s *Session) chan struct{} { return s.outputs },
		"PUT /v1/connections/{id}": func(s *Session) chan struct{} { return s.inputs },
		"POST /v1/dns":             func(s *Session) chan struct{} { return s.lookups },
	} {
		known := all[pattern]
		known.pool = pool
		all[pattern] = known
	}

	return all
}

func calls(s *Session) chan struct{} { return s.slots }

func bodyID(request *http.Request) string {
	if request.GetBody == nil {
		return ""
	}

	body, err := request.GetBody()
	if err != nil {
		return ""
	}

	var params struct {
		ID string `json:"id"`
	}

	_ = json.UnmarshalRead(body, &params) // Without an id, there's nothing to cancel.

	return params.ID
}

// transport sends the host's requests on the one connection, and holds the guest to the limits of each operation.
type transport struct {
	session *Session
	mux     *http.ServeMux // names the route of a request
	routes  map[string]route
}

func newTransport(session *Session) *transport {
	made := &transport{session: session, mux: http.NewServeMux(), routes: routes()}
	for pattern := range made.routes {
		made.mux.Handle(pattern, http.NotFoundHandler()) // Only its pattern counts.
	}

	return made
}

// RoundTrip sends one request. A refusal of the guest is a *GuestError, not a response.
func (t *transport) RoundTrip(request *http.Request) (*http.Response, error) {
	trade, known, err := t.open(request)
	if err != nil {
		if request.Body != nil {
			_ = request.Body.Close()
		}

		return nil, err
	}

	response, err := t.send(trade, known, request)
	if err != nil {
		t.session.abandon(request.Context(), trade.gaveUp(), known, request)
		_ = trade.Close() // The call's error is the one to report.

		return nil, err
	}

	return response, nil
}

// open takes a place for the stream of a request. The exchange has no context yet.
func (t *transport) open(request *http.Request) (*exchange, route, error) {
	_, pattern := t.mux.Handler(request)

	known, found := t.routes[pattern]
	if !found {
		return nil, known, fmt.Errorf("%w: %s %s", errRoute, request.Method, request.URL.Path)
	}

	err := t.session.Err()
	if err != nil {
		return nil, known, err
	}

	pool := known.pool(t.session)

	select {
	case pool <- struct{}{}:
	default:
		return nil, known, ErrBusy
	}

	made := new(exchange)
	made.session, made.done = t.session, func() { <-pool }

	return made, known, nil
}

// send waits for the headers within their time, and gives the caller a response of the host's own making, with the
// guest's body behind the limits of its shape.
func (t *transport) send(
	trade *exchange,
	known route,
	request *http.Request,
) (*http.Response, error) {
	ctx, cancel := context.WithCancelCause(request.Context())
	trade.cancel, trade.gaveUp = cancel, func() bool { return ctx.Err() != nil }

	if known.shape == patched {
		var stop context.CancelFunc

		ctx, stop = context.WithTimeoutCause(ctx, patchLimit, ErrSlow)
		done := trade.done
		trade.done = func() {
			stop()
			done()
		}
	}

	timer := time.AfterFunc(known.limit, func() { cancel(ErrSlow) })
	response, err := t.session.conn.RoundTrip(request.WithContext(ctx))
	late := !timer.Stop()

	if response != nil {
		trade.body = response.Body
	}

	switch ended := t.session.Err(); {
	case ended != nil:
		return nil, ended
	case late || errors.Is(context.Cause(ctx), ErrSlow):
		return nil, fmt.Errorf("%w: no answer in %s", ErrSlow, known.limit)
	case err != nil:
		return nil, quoted(err)
	}

	return trade.respond(known, request, response.StatusCode)
}

// respond makes the response of a request that the guest answered with status.
func (x *exchange) respond(known route, request *http.Request, got int) (*http.Response, error) {
	status, kind := http.StatusOK, "application/json"

	switch known.shape {
	case nothing:
		status = http.StatusNoContent
	case lines, reports:
		kind = "application/x-ndjson"
	case open, patched, received, queries:
		kind = "application/octet-stream"
	case answered, waits:
	}

	if got != status {
		return nil, x.refused(got)
	}

	body, err := x.bounded(known)
	if err != nil {
		return nil, err
	}

	// Nothing of the guest's headers reaches the caller.
	response := new(http.Response)
	response.Status, response.StatusCode = http.StatusText(status), status
	response.Proto, response.ProtoMajor = "HTTP/2.0", 2
	response.Header = http.Header{"Content-Type": {kind}}
	response.ContentLength, response.Body, response.Request = -1, body, request

	return response, nil
}

// refused reads the guest's error.
func (x *exchange) refused(status int) error {
	data, err := x.readWhole(maxAnswer, true)
	if err != nil {
		return err
	}

	var refusal Error

	err = checked(validError, "reason", "message")(data)
	if err == nil {
		err = parse(data, &refusal)
	}

	if err != nil {
		return x.violate(fmt.Errorf("status %d: %w", status, err))
	}

	return &GuestError{
		Status: status, Reason: refusal.Reason,
		Message: refusal.Message[:min(len(refusal.Message), maxText)],
	}
}

type body struct {
	io.Reader
	io.Closer
}

// bounded is the body that the caller reads. An answer with JSON has arrived and passed its check by then.
func (x *exchange) bounded(known route) (io.ReadCloser, error) {
	switch known.shape {
	case waits:
		return &body{&waited{exchange: x, check: known.check, held: nil, err: nil}, x}, nil
	case lines, reports:
		return &body{x.events(known.shape), x}, nil
	case received:
		return &body{&raw{x}, x}, nil
	case patched:
		return &body{&patchBody{exchange: x, total: 0}, x}, nil
	case open:
		return &body{&silent{x}, x}, nil
	case queries:
		return &body{&frames{exchange: x, ready: nil}, x}, nil
	case answered, nothing:
	}

	data, err := x.held(known)
	if err != nil {
		return nil, err
	}

	err = x.Close()
	if err != nil {
		return nil, err
	}

	return io.NopCloser(bytes.NewReader(data)), nil
}

// events is the body of a stream of lines.
func (x *exchange) events(form shape) *events {
	made := new(events)
	made.exchange, made.left, made.take = x, messageLimit, isExit

	if form == reports {
		made.take, made.endless = isReport, true
	}

	return made
}

// held reads an answer that's whole before the caller gets it: nothing, or an object that passes its check.
func (x *exchange) held(known route) ([]byte, error) {
	if known.shape == nothing {
		return x.readWhole(0, true)
	}

	data, err := x.readWhole(maxAnswer, true)
	if err != nil {
		return nil, err
	}

	err = known.check(data)
	if err != nil {
		return nil, x.violate(err)
	}

	return data, nil
}
