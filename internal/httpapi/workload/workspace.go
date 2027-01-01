// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
)

// maxBranch is the longest name of a branch that the API's schema allows.
const maxBranch = 255

// RecordInstanceWorkspace keeps what the supervisor of an instance says about its
// workload's workspace, which is what the guest claims.
func (h *Handler) RecordInstanceWorkspace(
	ctx context.Context, request RecordInstanceWorkspaceRequestObject,
) (RecordInstanceWorkspaceResponseObject, error) {
	if h.api == nil {
		return h.claimWorkspace(ctx, request)
	}

	caller, _ := httpserver.CallerFrom(ctx)

	who, proven := caller.Detail.(instance)
	if !proven {
		return nil, errNotProven
	}

	// Any other ID gets the answer of an instance that doesn't exist.
	if request.Id != who.id {
		return nil, problemdetails.New(http.StatusNotFound, "NotFound", "no such instance")
	}

	status, valid := statusOf(request)
	if !valid {
		return nil, problemdetails.New(http.StatusBadRequest, "InvalidRequest",
			"the commit or the branch is missing or malformed")
	}

	err := h.api.Instances.RecordWorkspace(ctx, caller.ID, who.number, status)

	switch {
	case errors.Is(err, workloads.ErrClaimRefused):
		return nil, problemdetails.New(http.StatusConflict, "WorkspaceNotAccepted",
			"the instance has a stop")
	case errors.Is(err, workloads.ErrInstanceNotCurrent):
		return nil, notCurrent()
	case err != nil:
		return nil, unavailable(err)
	}

	return RecordInstanceWorkspace204Response{}, nil
}

// claimWorkspace answers on link.sock, where the body names the worker's claim, until
// a supervisor has its token.
func (h *Handler) claimWorkspace(
	ctx context.Context, request RecordInstanceWorkspaceRequestObject,
) (RecordInstanceWorkspaceResponseObject, error) {
	var none workloads.Claim

	claim, status, valid := workspaceOf(request)
	if !valid {
		return h.refuseWorkspace(ctx, none, invalidRequest()), nil
	}

	err := h.claims.ClaimRecordWorkspace(ctx, claim, status)
	if err != nil {
		return h.refuseWorkspace(ctx, claim, workspaceRefusal(ctx, err)), nil
	}

	return RecordInstanceWorkspace204Response{}, nil
}

func (h *Handler) refuseWorkspace(
	ctx context.Context, claim workloads.Claim, why problem,
) RecordInstanceWorkspacedefaultApplicationProblemPlusJSONResponse {
	return RecordInstanceWorkspacedefaultApplicationProblemPlusJSONResponse(
		h.refuse(ctx, claim, why),
	)
}

// workspaceRefusal says how to answer an error of the claims.
func workspaceRefusal(ctx context.Context, err error) problem {
	switch {
	case errors.Is(err, workloads.ErrClaimRefused):
		return problem{
			http.StatusConflict, "WorkspaceNotAccepted",
			"this worker and run don't hold this instance's claim with this reservation, " +
				"or the instance has ended or has a stop", nil,
		}
	case errors.Is(err, workloads.ErrWorkloadNotFound):
		return problem{http.StatusNotFound, "NotFound", "no such instance", nil}
	case ctx.Err() != nil:
		return problem{
			http.StatusServiceUnavailable, "Cancelled", "the request was cancelled", nil,
		}
	default:
		return problem{
			http.StatusServiceUnavailable, "DatabaseUnavailable",
			"couldn't record the workspace", err,
		}
	}
}

// workspaceOf reads the claim and the status that a request on link.sock names.
func workspaceOf(
	request RecordInstanceWorkspaceRequestObject,
) (workloads.Claim, workloads.WorkspaceStatus, bool) {
	var claim workloads.Claim

	status, valid := statusOf(request)

	body := request.Body
	if body == nil || body.Id == nil || body.Run == nil || body.Reservation == nil {
		return claim, status, false
	}

	claim, named := claimNamed(request.Id, *body.Id, *body.Run, *body.Reservation)

	return claim, status, named && valid
}

// statusOf reads the status that a request names.
func statusOf(
	request RecordInstanceWorkspaceRequestObject,
) (workloads.WorkspaceStatus, bool) {
	var status workloads.WorkspaceStatus

	body := request.Body
	if body == nil {
		return status, false
	}

	status.Commit = body.Commit
	if body.Branch != nil {
		status.Branch = *body.Branch
	}

	return status, workloads.CommitFormat(status.Commit) != "" &&
		(body.Branch == nil || isBranch(status.Branch))
}

// isBranch says whether a name can be stored as a branch.
func isBranch(name string) bool {
	return name != "" && len(name) <= maxBranch && !strings.ContainsFunc(name, unicode.IsControl)
}
