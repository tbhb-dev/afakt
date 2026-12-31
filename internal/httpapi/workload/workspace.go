// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"unicode"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/typeid"
	sdk "go.tbhb.dev/afakt/sdk/go/workload"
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

// maxNumber is the largest run and reservation that the API's schema allows.
const maxNumber = 1<<53 - 1

// claimNamed reads a claim from its parts, each in the API's form.
func claimNamed(instanceID, workerID string, run, reservation int) (workloads.Claim, bool) {
	instance, instanceErr := typeid.Parse("workload_instance", instanceID)
	worker, workerErr := typeid.Parse("worker", workerID)

	claim := workloads.Claim{
		InstanceID: instance, WorkerID: worker, Run: int64(run), Reservation: int64(reservation),
	}

	// The API wants the prefix, which Parse doesn't.
	return claim, instanceErr == nil && workerErr == nil &&
		instance == instanceID && worker == workerID &&
		claim.Run >= 1 && claim.Run <= maxNumber &&
		claim.Reservation >= 1 && claim.Reservation <= maxNumber
}

// undecoded answers a request on link.sock whose parameters or body don't decode.
func (h *Handler) undecoded(writer http.ResponseWriter, request *http.Request, _ error) {
	var none workloads.Claim

	answer := h.refuseWorkspace(request.Context(), none, invalidRequest())

	err := answer.VisitRecordInstanceWorkspaceResponse(writer)
	if err != nil {
		h.unsent(writer, request, err)
	}
}

// unsent notes an answer that didn't reach its caller. It writes nothing, because a part
// of the answer can be on its way.
func (h *Handler) unsent(_ http.ResponseWriter, request *http.Request, _ error) {
	h.log.DebugContext(request.Context(), "a supervisor didn't get its answer")
}

// problem is why the server refuses a request.
type problem struct {
	status       int
	code, detail string
	// cause is what failed in the server, which the log gets and no caller does.
	cause error
}

func invalidRequest() problem {
	return problem{
		http.StatusBadRequest, "InvalidRequest", "invalid request about an instance", nil,
	}
}

// refuseWorkspace logs a refusal and returns its answer. The claim is empty for a request that
// doesn't decode.
func (h *Handler) refuseWorkspace(
	ctx context.Context, claim workloads.Claim, why problem,
) RecordInstanceWorkspacedefaultApplicationProblemPlusJSONResponse {
	var trace [16]byte

	_, _ = rand.Read(trace[:]) // It never fails.

	traceID := hex.EncodeToString(trace[:])

	attrs := []any{
		"code",
		why.code,
		"instance",
		claim.InstanceID,
		"worker_id",
		claim.WorkerID,
		"trace_id",
		traceID,
	}
	if why.cause != nil {
		attrs = append(attrs, "error", why.cause)
	}

	h.log.WarnContext(ctx, "refused a supervisor's request about an instance", attrs...)

	return RecordInstanceWorkspacedefaultApplicationProblemPlusJSONResponse{
		StatusCode: why.status,
		Body: sdk.Error{
			Title: http.StatusText(why.status), Status: why.status, Code: why.code,
			Detail: why.detail, TraceID: traceID, Errors: nil,
		},
	}
}
