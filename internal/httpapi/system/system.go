// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package system

import (
	"context"
	"errors"
	"net/http"

	sdk "go.tbhb.dev/afakt/sdk/go/system"
)

// GetHealth says whether the server can answer requests. Anybody can ask, so it names no
// service.
func (h *Handler) GetHealth(
	ctx context.Context, _ GetHealthRequestObject,
) (GetHealthResponseObject, error) {
	ready, err := h.deps.Ready(ctx)
	if err != nil {
		// A caller who has left isn't a failure of the server.
		if errors.Is(err, ctx.Err()) {
			return unanswered{}, nil
		}

		return nil, err
	}

	status := sdk.HealthStatusFailing
	if ready {
		status = sdk.HealthStatusOk
	}

	return GetHealth200JSONResponse{Status: status}, nil
}

// GetStatus says which server answers, and how busy it is.
func (h *Handler) GetStatus(
	context.Context, GetStatusRequestObject,
) (GetStatusResponseObject, error) {
	return GetStatus200JSONResponse{
		Version: h.deps.Version, Pid: h.deps.PID, Requests: h.deps.Requests.Running(),
	}, nil
}

// GetVersion says the version of the server's afakt, and nothing about the computer.
func (h *Handler) GetVersion(
	context.Context, GetVersionRequestObject,
) (GetVersionResponseObject, error) {
	return GetVersion200JSONResponse{Version: h.deps.Version}, nil
}

// unanswered writes nothing, as /healthz and /readyz do for a caller who has left.
type unanswered struct{}

func (unanswered) VisitGetHealthResponse(http.ResponseWriter) error { return nil }
