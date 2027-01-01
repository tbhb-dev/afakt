// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package system

import (
	"errors"
	"log/slog"
	"net/http"

	"go.tbhb.dev/afakt/internal/platform/health"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	"go.tbhb.dev/afakt/internal/platform/webroutes"
)

// What api/system/v1 allows at most.
const (
	// VersionRoute is the system route that an authenticated client of af can use.
	VersionRoute = "GET /api/v1/system/version"

	maxVersion = 128 // In bytes.
	maxPID     = 1<<32 - 1
)

var errDeps = errors.New("the handler of the group system needs a log, the readiness, " +
	"a version of 1 to 128 bytes, a process ID of 1 to 4294967295, and the requests")

// Requests says how much work the server does. An *httpserver.Requests is one. The server
// has to leave the status route out of that count, so that an answer doesn't count itself.
type Requests interface{ Running() int }

// Deps is what the program passes to the handler.
type Deps struct {
	Log      *slog.Logger
	Ready    health.Readiness
	Version  string
	PID      int // The server's process.
	Requests Requests
}

// Handler answers the operations of the group system.
type Handler struct {
	deps     Deps
	problems problemdetails.Errors
	server   ServerInterface
}

var _ StrictServerInterface = (*Handler)(nil)

// New returns the handler of the group system.
func New(deps Deps) (*Handler, error) {
	if deps.Log == nil || deps.Ready == nil || deps.Version == "" ||
		len(deps.Version) > maxVersion || deps.PID <= 0 || int64(deps.PID) > maxPID ||
		deps.Requests == nil {
		return nil, errDeps
	}

	handler := &Handler{deps: deps, problems: problemdetails.Errors{Log: deps.Log}, server: nil}
	handler.server = NewStrictHandlerWithOptions(handler, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  handler.problems.Request,
		ResponseErrorHandlerFunc: handler.problems.Response,
	})

	return handler, nil
}

// RegisterHTTP adds the routes of the group to mux. Who can call each one is for the server
// to check: the health and the version are for anybody, and the status isn't.
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	HandlerWithOptions(h.server, StdHTTPServerOptions{
		BaseURL: "", BaseRouter: mux, Middlewares: nil, ErrorHandlerFunc: h.problems.Request,
	})
}

// RegisterVersion adds only the version route to a mux for authenticated clients.
func (h *Handler) RegisterVersion(mux *http.ServeMux) {
	mux.HandleFunc(VersionRoute, h.server.GetVersion)
}

// RegisterWeb adds the routes that a browser can use, which are the health and the version.
func (h *Handler) RegisterWeb(routes webroutes.Registry) error {
	return errors.Join(
		routes.Handle("GET /api/v1/system/health", http.HandlerFunc(h.server.GetHealth)),
		routes.Handle(VersionRoute, http.HandlerFunc(h.server.GetVersion)),
	)
}
