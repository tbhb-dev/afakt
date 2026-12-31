// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/api"
	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

var (
	_ StrictServerInterface = (*Handler)(nil)

	errIncomplete = errors.New("the workloads API needs the module of workloads, and a log")
)

// InputRoute is the pattern of the upload of an input, and InputLimit the most
// bytes of its body that the server of the mux has to take, one more than an
// input has at most, so that the handler says why it refuses that one.
const (
	InputRoute = "POST /api/v1/workloads/inputs"
	InputLimit = 8<<20 + 1
)

// Workloads is what the module of workloads does for people and programs, in the
// server's project.
type Workloads interface {
	CreateWorkload(ctx context.Context, request workloads.CreateWorkloadRequest) (
		workloads.WorkloadRecord, error)
	ListWorkloads(ctx context.Context, after string, limit int) (workloads.WorkloadPage, error)
	GetWorkload(ctx context.Context, id string) (workloads.WorkloadRecord, error)
	GetInstance(ctx context.Context, workloadID, instanceID string) (workloads.Instance, error)
	StopInstance(ctx context.Context, workloadID, instanceID string, grace time.Duration) error
	ReadOutput(ctx context.Context, query workloads.OutputQuery) (workloads.OutputSlice, error)
	StoreInput(ctx context.Context, size int64, digest string, body io.Reader) (
		workloads.ContentRef, error)
}

// Deps is what the handler calls.
type Deps struct {
	Workloads Workloads
	Log       *slog.Logger
}

// Handler serves the workloads API.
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

	const schemas = "workloads/v1/schemas/"

	guard, err := apiwire.Guard(api.Schemas, map[string]apiwire.Route{
		createRoute: {Schema: schemas + "WorkloadSpec.yaml", Limit: 0, Refusal: nil},
		"POST /api/v1/workloads/{id}/instances/{instance}/stop": {
			Schema: schemas + "WorkloadStopRequest.yaml", Limit: 0, Refusal: nil,
		},
	}, problems)
	if err != nil {
		return nil, fmt.Errorf("set up the workloads API: %w", err)
	}

	return &Handler{workloads: deps.Workloads, problems: problems, guard: guard}, nil
}

// RegisterHTTP adds the routes to mux. No route checks who calls, so the server
// of mux has to refuse every caller that may not have them.
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	strict := NewStrictHandlerWithOptions(h, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  h.problems.Request,
		ResponseErrorHandlerFunc: h.problems.Response,
	})

	_ = HandlerWithOptions(strict, StdHTTPServerOptions{
		BaseURL: "", BaseRouter: mux,
		Middlewares:      []MiddlewareFunc{h.guard, waitForRegistry},
		ErrorHandlerFunc: h.problems.Request,
	})
}

// createRoute is the route that asks a registry about an image, which can take
// longer than the server gives a request.
const createRoute = "POST /api/v1/workloads"

// createLimit is how long the answer to a create may take.
const createLimit = 30 * time.Second

// waitForRegistry gives the answer to a create more time than other answers get.
func waitForRegistry(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Pattern == createRoute {
			// Without a deadline to move, the server's own limit stands.
			_ = http.NewResponseController(writer).SetWriteDeadline(time.Now().Add(createLimit))
		}

		next.ServeHTTP(writer, request)
	})
}
