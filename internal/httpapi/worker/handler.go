// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package worker serves the API that a worker calls, on link.sock. Its methods
// convert and call, and the module of workloads decides.
//
//nolint:godoclint // gen.go carries a generated package comment.
package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"go.tbhb.dev/afakt/api"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/apiwire"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

// ReportRoute is the pattern of the reports of workers. The server of the mux
// has to give it no time limit, because a report waits for news.
const ReportRoute = "POST /v1/worker-reports"

var (
	_ StrictServerInterface = (*Handler)(nil)

	errIncomplete = errors.New("the worker API needs the module of workloads, and a log")
)

// Workloads is what the module of workloads does for a worker.
type Workloads interface {
	// Report saves a report, and waits until there's something to answer. It
	// fails with [workloads.ErrRemoved] for a removed worker.
	Report(ctx context.Context, report workloads.Report) (workloads.Answer, error)
	Preparation(ctx context.Context, claim workloads.Claim) (
		workloads.Preparation, workloads.DiskSizes, error)
	Claim(ctx context.Context, claim workloads.Claim) (workloads.ClaimAnswer, error)
	Refuse(ctx context.Context, refusal workloads.Refusal) error
	RecordOutcome(ctx context.Context, report workloads.OutcomeReport) error
	ConfirmEnd(ctx context.Context, report workloads.EndReport) error
	StoreOutput(ctx context.Context, part workloads.OutputPart, body io.Reader) (
		workloads.OutputAnswer, error)
}

// Deps is what the handler calls.
type Deps struct {
	Workloads Workloads
	Log       *slog.Logger
}

// Handler serves the worker API.
type Handler struct {
	workloads Workloads
	problems  problemdetails.Errors
	guard     func(http.Handler) http.Handler
}

// New returns the handler.
func New(deps Deps) (*Handler, error) {
	if deps.Workloads == nil || deps.Log == nil {
		return nil, errIncomplete
	}

	problems := problemdetails.Errors{Log: deps.Log}
	routes := make(map[string]apiwire.Route)

	for pattern, schema := range map[string]string{
		ReportRoute:                    "WorkerReport",
		"POST /v1/starts/{id}/claim":   "StartClaimRequest",
		"POST /v1/starts/{id}/refusal": "StartRefusal",
		"POST /v1/starts/{id}/outcome": "StartOutcomeReport",
		"POST /v1/starts/{id}/end":     "StartEndReport",
	} {
		routes[pattern] = apiwire.Route{
			Schema: "worker/v1/schemas/" + schema + ".yaml", Refusal: nil,
		}
	}

	guard, err := apiwire.Guard(api.Schemas, routes, problems)
	if err != nil {
		return nil, fmt.Errorf("set up the worker API: %w", err)
	}

	return &Handler{workloads: deps.Workloads, problems: problems, guard: guard}, nil
}

// RegisterHTTP adds the routes to mux. No route checks who calls, so the server
// of mux has to refuse every caller but a worker.
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	strict := NewStrictHandlerWithOptions(h, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  h.problems.Request,
		ResponseErrorHandlerFunc: h.problems.Response,
	})

	_ = HandlerWithOptions(strict, StdHTTPServerOptions{
		BaseURL: "", BaseRouter: mux, Middlewares: []MiddlewareFunc{h.guard},
		ErrorHandlerFunc: h.problems.Request,
	})
}
