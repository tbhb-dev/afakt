// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"go.tbhb.dev/afakt/api"
	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/modules/workloads"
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

	errIncomplete = errors.New(
		"the workload API needs a log, and either the claims of workloads or what its tokens need",
	)
)

// Claims is what the module of workloads says about a claimed instance.
type Claims interface {
	// RecordWorkspace keeps what the workspace of the claimed instance's workload
	// started with. The first answer stays.
	RecordWorkspace(
		ctx context.Context, claim workloads.Claim, status workloads.WorkspaceStatus,
	) error
}

// Deps is what the handler calls.
type Deps struct {
	Claims Claims //exhaustruct:optional
	Log    *slog.Logger
	// API is what the workload API needs. A handler has either it or Claims,
	// because each caller has one way at any time.
	API *API //exhaustruct:optional
}

// Handler serves the API that the host's side of a workload calls.
type Handler struct {
	claims   Claims
	api      *API
	log      *slog.Logger
	problems problemdetails.Errors
	guard    func(http.Handler) http.Handler
}

// New returns the handler.
func New(deps Deps) (*Handler, error) {
	if deps.Log == nil || deps.API == nil && deps.Claims == nil ||
		deps.API != nil && !deps.API.complete() {
		return nil, errIncomplete
	}

	problems := problemdetails.Errors{Log: deps.Log}

	guard, err := apiwire.Guard(api.Schemas, map[string]apiwire.Route{
		renewRoute: {
			Schema: "workload/v1/schemas/TokenRequest.yaml", Limit: bodyLimit, Refusal: nil,
		},
	}, problems)
	if err != nil {
		return nil, fmt.Errorf("set up the workload API: %w", err)
	}

	return &Handler{
		claims: deps.Claims, api: deps.API, log: deps.Log, problems: problems, guard: guard,
	}, nil
}

// RegisterHTTP adds the routes to mux: with an [API] those of [Routes], and
// otherwise the route for a workspace. The server of a mux with the routes of the
// workload API has to ask [Handler.Caller] about each request. The route for a
// workspace checks no caller, so the server of its mux has to refuse every caller
// but a workload's supervisor.
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	// Each error of the generated code can quote the request or the answer, so none of
	// them goes into an answer or the log.
	options := StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  h.undecoded,
		ResponseErrorHandlerFunc: h.unsent,
	}
	undecoded := h.undecoded

	if h.api != nil {
		options.RequestErrorHandlerFunc = h.problems.Request
		options.ResponseErrorHandlerFunc = h.problems.Response
		undecoded = h.problems.Request
	}

	routes := apiwire.Routes{ServeMux: mux, Keep: h.keeps}
	_ = HandlerWithOptions(NewStrictHandlerWithOptions(h, nil, options), StdHTTPServerOptions{
		BaseURL: "", BaseRouter: routes, Middlewares: []MiddlewareFunc{h.guard},
		ErrorHandlerFunc: undecoded,
	})
}

// keeps says whether this handler's mux takes a route.
func (h *Handler) keeps(pattern string) bool {
	if h.api == nil {
		return pattern == workspaceRoute
	}

	_, listed := Routes()[pattern]

	return listed
}
