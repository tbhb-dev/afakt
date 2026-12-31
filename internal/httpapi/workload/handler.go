// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"go.tbhb.dev/afakt/api"
	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

// bodyLimit is the most bytes of a message of the workload API.
const bodyLimit = 64 << 10

// credentialsRoute is the pattern of the route for the values of credentials.
const credentialsRoute = "GET /v1/workload-instances/{id}/credentials"

// workspaceRoute is the pattern of the route for what a workspace started with.
const workspaceRoute = "POST /v1/workload-instances/{id}/workspace"

var (
	_ StrictServerInterface = (*Handler)(nil)

	errIncomplete = errors.New("the workload API needs a log, and what its tokens need")
)

// Deps is what the handler calls.
type Deps struct {
	Log *slog.Logger
	// API is what the workload API needs.
	API *API
}

// Handler serves the API that the host's side of a workload calls.
type Handler struct {
	api      *API
	log      *slog.Logger
	problems problemdetails.Errors
	guard    func(http.Handler) http.Handler
}

// New returns the handler.
func New(deps Deps) (*Handler, error) {
	if deps.Log == nil || deps.API == nil || !deps.API.complete() {
		return nil, errIncomplete
	}

	problems := problemdetails.Errors{Log: deps.Log}

	guard, err := apiwire.Guard(api.Schemas, map[string]apiwire.Route{
		renewRoute: {
			Schema: "workload/v1/schemas/TokenRequest.yaml", Limit: bodyLimit, Refusal: nil,
		},
		workspaceRoute: {
			Schema: "workload/v1/schemas/InstanceWorkspace.yaml", Limit: bodyLimit,
			Refusal: nil,
		},
	}, problems)
	if err != nil {
		return nil, fmt.Errorf("set up the workload API: %w", err)
	}

	return &Handler{api: deps.API, log: deps.Log, problems: problems, guard: guard}, nil
}

// RegisterHTTP adds the routes of [Routes] to mux. The server of the mux has to ask
// [Handler.Caller] about each request.
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	// No error of the generated code goes into an answer, because it can quote the
	// request or the answer.
	options := StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  h.problems.Request,
		ResponseErrorHandlerFunc: h.problems.Response,
	}
	mux.HandleFunc(ModelRoute, h.serveModel)

	routes := apiwire.Routes{ServeMux: mux, Keep: keeps}
	_ = HandlerWithOptions(NewStrictHandlerWithOptions(h, nil, options), StdHTTPServerOptions{
		BaseURL: "", BaseRouter: routes, Middlewares: []MiddlewareFunc{h.guard},
		ErrorHandlerFunc: h.problems.Request,
	})
}

// keeps says whether the mux takes a route: only one that has an audience.
func keeps(pattern string) bool {
	_, listed := Routes()[pattern]

	return listed
}
