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

// RecordInstanceWorkspace keeps what the supervisor of a claimed instance says about
// its workload's workspace, which is what the guest claims.
func (h *Handler) RecordInstanceWorkspace(
	ctx context.Context, request RecordInstanceWorkspaceRequestObject,
) (RecordInstanceWorkspaceResponseObject, error) {
	caller, _ := httpserver.CallerFrom(ctx)

	who, proven := caller.Detail.(instance)
	if !proven {
		return nil, errNotProven
	}

	// Any other ID gets the answer of an instance that doesn't exist.
	if request.Id != who.id {
		return nil, problemdetails.New(http.StatusNotFound, "NotFound", "no such instance")
	}

	status, valid := workspaceOf(request)
	if !valid {
		return nil, problemdetails.New(
			http.StatusBadRequest, "InvalidRequest", "invalid request about an instance",
		)
	}

	err := h.api.Instances.RecordWorkspace(ctx, caller.ID, int64(caller.Instance), status)
	if err != nil {
		return nil, h.noWorkspace(ctx, who.id, err)
	}

	return RecordInstanceWorkspace204Response{}, nil
}

// noWorkspace says how to answer an error of the records.
func (h *Handler) noWorkspace(ctx context.Context, instanceID string, err error) error {
	var answer error

	switch {
	case errors.Is(err, workloads.ErrClaimRefused):
		answer = problemdetails.New(http.StatusConflict, "WorkspaceNotAccepted",
			"the instance has a stop")
	case errors.Is(err, workloads.ErrInstanceNotCurrent):
		answer = notCurrent()
	default:
		return unavailable(err)
	}

	h.log.WarnContext(ctx, "refused a supervisor's record of a workspace",
		"instance", instanceID, "answer", answer)

	return answer
}

// workspaceOf reads the status that a request names.
func workspaceOf(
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
