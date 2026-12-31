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
)

// maxBranch is the longest name of a branch that the API's schema allows.
const maxBranch = 255

// RecordInstanceWorkspace keeps what the supervisor of a claimed instance says about
// its workload's workspace, which is what the guest claims.
func (h *Handler) RecordInstanceWorkspace(
	ctx context.Context, request RecordInstanceWorkspaceRequestObject,
) (RecordInstanceWorkspaceResponseObject, error) {
	var none workloads.Claim

	claim, status, valid := workspaceOf(request)
	if !valid {
		return h.refuseWorkspace(ctx, none, invalidRequest()), nil
	}

	err := h.claims.RecordWorkspace(ctx, claim, status)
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

// workspaceOf reads the claim and the status that a request names.
func workspaceOf(
	request RecordInstanceWorkspaceRequestObject,
) (workloads.Claim, workloads.WorkspaceStatus, bool) {
	var (
		claim  workloads.Claim
		status workloads.WorkspaceStatus
	)

	body := request.Body
	if body == nil {
		return claim, status, false
	}

	claim, named := claimNamed(request.Id, body.Id, body.Run, body.Reservation)

	status.Commit = body.Commit
	if body.Branch != nil {
		status.Branch = *body.Branch
	}

	return claim, status, named && workloads.CommitFormat(status.Commit) != "" &&
		(body.Branch == nil || isBranch(status.Branch))
}

// isBranch says whether a name can be stored as a branch.
func isBranch(name string) bool {
	return name != "" && len(name) <= maxBranch && !strings.ContainsFunc(name, unicode.IsControl)
}
