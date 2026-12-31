// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workflows

import (
	"context"
	"log/slog"
	"net/http"

	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

type handler struct{}

var _ StrictServerInterface = handler{}

// RegisterHTTP adds the workflow routes to a mux that serves authenticated callers.
func RegisterHTTP(mux *http.ServeMux, log *slog.Logger) {
	problems := problemdetails.Errors{Log: log}

	server := NewStrictHandlerWithOptions(handler{}, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  problems.Request,
		ResponseErrorHandlerFunc: problems.Response,
	})
	HandlerWithOptions(server, StdHTTPServerOptions{
		BaseURL: "", BaseRouter: mux, Middlewares: nil, ErrorHandlerFunc: problems.Request,
	})
}

func (handler) ListWorkflows(
	context.Context,
	ListWorkflowsRequestObject,
) (ListWorkflowsResponseObject, error) {
	return ListWorkflows200JSONResponse{Workflows: []map[string]any{}}, nil
}
