// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	sdk "go.tbhb.dev/afakt/sdk/go/workloads"
)

// Workloads is the part of the workloads module that the handler uses.
type Workloads interface {
	ListWorkloads(ctx context.Context, after string, limit int) (workloads.WorkloadPage, error)
}

// Deps supplies the workloads and the request log.
type Deps struct {
	Workloads Workloads
	Log       *slog.Logger
}

var errDeps = errors.New("the workloads handler needs workloads and a log")

// Handler serves the workload collection read.
type Handler struct {
	list http.HandlerFunc
}

// New builds the list handler.
func New(deps Deps) (*Handler, error) {
	if deps.Workloads == nil || deps.Log == nil {
		return nil, errDeps
	}

	problems := problemdetails.Errors{Log: deps.Log}
	server := NewStrictHandlerWithOptions(
		listOperation{StrictServerInterface: nil, workloads: deps.Workloads},
		nil,
		StrictHTTPServerOptions{
			RequestErrorHandlerFunc: problems.Request, ResponseErrorHandlerFunc: problems.Response,
		},
	)
	wrapper := ServerInterfaceWrapper{
		Handler:            server,
		HandlerMiddlewares: nil,
		ErrorHandlerFunc:   problems.Request,
	}

	return &Handler{list: wrapper.ListWorkloads}, nil
}

// RegisterHTTP registers the implemented operation. The server authorizes the socket caller.
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/workloads", h.list)
}

type listOperation struct {
	// Only ListWorkloads is registered. The other operations have no handlers here.
	StrictServerInterface

	workloads Workloads
}

func (h listOperation) ListWorkloads(
	ctx context.Context, request ListWorkloadsRequestObject,
) (ListWorkloadsResponseObject, error) {
	limit, after := workloads.WorkloadListLimit, ""
	if request.Params.Limit != nil {
		limit = *request.Params.Limit
	}

	if request.Params.After != nil {
		after = *request.Params.After
		if after == "" {
			return nil, invalidPage()
		}
	}

	page, err := h.workloads.ListWorkloads(ctx, after, limit)
	if errors.Is(err, workloads.ErrInvalidWorkloadPage) {
		return nil, invalidPage()
	}

	if err != nil {
		return nil, err
	}

	items := make([]sdk.WorkloadSummary, 0, len(page.Workloads))
	result := ListWorkloads200JSONResponse{Workloads: items, Total: page.Total, NextAfter: nil}

	for _, item := range page.Workloads {
		result.Workloads = append(result.Workloads, sdk.WorkloadSummary{
			Id:        item.ID,
			Image:     item.Image,
			Phase:     sdk.WorkloadSummaryPhase(item.Phase),
			CreatedAt: item.CreatedAt.Format(time.RFC3339Nano),
		})
	}

	if page.NextAfter != "" {
		result.NextAfter = &page.NextAfter
	}

	return result, nil
}

func invalidPage() error {
	return problemdetails.New(
		http.StatusBadRequest,
		"InvalidRequest",
		workloads.ErrInvalidWorkloadPage.Error(),
	)
}
