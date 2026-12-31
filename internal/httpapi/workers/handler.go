// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/apiroute"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

var (
	_ StrictServerInterface = (*Handler)(nil)

	errDeps = errors.New("the handler of the group workers needs a log")
)

// Directory shows, changes and removes the workers that the server knows.
type Directory interface {
	List(ctx context.Context) ([]workloads.Worker, error)
	// Get takes a name or an ID, and fails with workloads.ErrWorkerNotFound.
	Get(ctx context.Context, ref string) (workloads.Worker, error)
	// Remove fails with workloads.ErrStale unless the worker still has this ID and
	// revision, and with a [workloads.HasWorkloadsError] without force while it has
	// workloads.
	Remove(ctx context.Context, ref, id string, revision uint64, force bool) (
		workloads.Removal, error)
	// Label changes the labels of people, under the same condition.
	Label(
		ctx context.Context, ref, id string, revision uint64, changes []workloads.LabelChange,
	) (workloads.Worker, error)
	// Cordon closes a worker to new workloads or opens it, under the same condition.
	Cordon(
		ctx context.Context, ref, id string, revision uint64, unschedulable bool,
	) (workloads.Worker, error)
}

// Deps is what the program passes to the handler.
type Deps struct {
	Log *slog.Logger
	// Workers is nil on a server without the lock on its database, and its routes then
	// never read or change the table.
	Workers Directory
}

// Handler answers the operations of the group workers.
type Handler struct {
	StrictServerInterface // The operations on worker tokens, which are TokenHandler's.

	deps     Deps
	problems problemdetails.Errors
	server   ServerInterface
}

// New returns the handler of the group workers.
func New(deps Deps) (*Handler, error) {
	if deps.Log == nil {
		return nil, errDeps
	}

	handler := &Handler{
		StrictServerInterface: nil, deps: deps,
		problems: problemdetails.Errors{Log: deps.Log}, server: nil,
	}
	handler.server = NewStrictHandlerWithOptions(handler, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  handler.problems.Request,
		ResponseErrorHandlerFunc: handler.fail,
	})

	return handler, nil
}

// RegisterHTTP adds the routes of the group to mux. They answer only a caller that the
// server of mux knows.
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	const (
		all    = "/api/v1/workers"
		one    = all + "/{ref}"
		cordon = "POST " + one + "/cordon"
		open   = "POST " + one + "/uncordon"
	)

	checks := map[string]func(http.ResponseWriter, *http.Request) error{
		"GET " + all: nil, "GET " + one: nil,
		"PATCH " + one: checkPatch, "DELETE " + one: checkRemoval,
		cordon: checkCordon, open: checkCordon,
	}

	routes := make(map[string]apiroute.Route, len(checks))
	for pattern, check := range checks {
		if h.deps.Workers == nil {
			check = withoutWorkers
		}

		routes[pattern] = apiroute.Route{Check: check, Limit: 0, Answer: 0}
	}

	HandlerWithOptions(h.server, StdHTTPServerOptions{
		BaseURL:          "",
		Middlewares:      nil,
		BaseRouter:       listed{apiroute.Mux{ServeMux: mux, Problems: h.problems, Routes: routes}},
		ErrorHandlerFunc: h.problems.Request,
	})
}

// listed takes only the routes that it lists. The generated code adds every route of the
// group, and those for worker tokens are TokenHandler's.
type listed struct{ apiroute.Mux }

// HandleFunc adds the route with the pattern, if the list has it.
func (l listed) HandleFunc(pattern string, next func(http.ResponseWriter, *http.Request)) {
	if _, found := l.Routes[pattern]; found {
		l.Mux.HandleFunc(pattern, next)
	}
}
