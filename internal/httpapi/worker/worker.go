// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/bytesize"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	"go.tbhb.dev/afakt/internal/platform/typeid"
	api "go.tbhb.dev/afakt/sdk/go/worker"
)

// workerOf returns the ID of the worker whose certificate makes the request.
func workerOf(ctx context.Context) (string, error) {
	caller, _ := httpserver.CallerFrom(ctx)
	if caller.ID == "" {
		return "", errNotProven
	}

	return caller.ID, nil
}

// ReportWorker saves a worker's report, and answers with its reservations and stops.
func (h *Handler) ReportWorker(
	ctx context.Context, request ReportWorkerRequestObject,
) (ReportWorkerResponseObject, error) {
	workerID, err := workerOf(ctx)
	if err != nil {
		return nil, err
	}

	report, err := reportOf(*request.Body)
	if err != nil {
		return nil, invalid()
	}

	report.ID = workerID

	answer, err := h.workloads.Report(ctx, report)
	if err != nil {
		return nil, failure(err, "")
	}

	return answerOf(answer), nil
}

// GetInstancePreparation says what a worker needs to prepare a reserved instance.
func (h *Handler) GetInstancePreparation(
	ctx context.Context, request GetInstancePreparationRequestObject,
) (GetInstancePreparationResponseObject, error) {
	claim, err := claimOf(ctx, request.Id, request.Params.Run, request.Params.Reservation)
	if err != nil {
		return nil, err
	}

	needs, disks, err := h.workloads.Preparation(ctx, claim)
	if err != nil {
		return nil, failure(err, "PreparationNotAccepted")
	}

	var answer GetInstancePreparation200JSONResponse

	answer.WorkloadID, answer.Image, answer.ImageDigest = needs.WorkloadID, needs.Image,
		needs.ImageDigest
	answer.Resources.Vcpus, answer.Resources.Memory = needs.VCPUs, needs.Memory
	answer.Disks = []api.InstanceDisk{
		{Name: api.InstanceDiskNameWorkspace, Size: bytesize.FormatBytes(disks.Workspace)},
		{Name: api.InstanceDiskNameScratch, Size: bytesize.FormatBytes(disks.Scratch)},
	}

	return answer, nil
}

// ClaimInstance gives a reserved instance to its worker.
func (h *Handler) ClaimInstance(
	ctx context.Context, request ClaimInstanceRequestObject,
) (ClaimInstanceResponseObject, error) {
	body := request.Body

	claim, err := claimOf(ctx, request.Id, body.Run, body.Reservation)
	if err != nil {
		return nil, err
	}

	claimed, err := h.workloads.Claim(ctx, claim)
	if err != nil {
		return nil, failure(err, "ClaimNotAccepted")
	}

	var answer ClaimInstance200JSONResponse

	if ended := claimed.Ended; ended != nil {
		answer.Ended = &api.InstanceDisposition{
			Outcome: api.InstanceDispositionOutcome(apiwire.Code(ended.Outcome)),
			Reason:  optional(apiwire.Code(ended.Reason)),
		}

		return answer, nil
	}

	receipt := claimed.Receipt
	answer.Receipt = &api.InstanceClaimReceipt{
		Control: int(receipt.Control), Run: int(receipt.Run),
		ClaimedAt: receipt.ClaimedAt.UTC().Format(time.RFC3339Nano),
		Deadline:  stamp(receipt.Deadline), ExpiresAt: stamp(receipt.ExpiresAt),
		Stopped: receipt.Stopped,
		Command: receipt.Command, LlmProfile: optional(receipt.LLMProfile),
		StdinContent: nil,
		Workspace:    workspaceOf(receipt.Workspace),
	}

	if ref := receipt.StdinContent; ref != nil {
		answer.Receipt.StdinContent = &api.WorkloadContentRef{
			Id: ref.ID, Size: int(ref.Size), Digest: ref.Digest,
		}
	}

	return answer, nil
}

// RefuseInstance takes a worker's word that it doesn't take a reserved instance.
func (h *Handler) RefuseInstance(
	ctx context.Context, request RefuseInstanceRequestObject,
) (RefuseInstanceResponseObject, error) {
	body := request.Body

	claim, err := claimOf(ctx, request.Id, body.Run, body.Reservation)
	if err != nil {
		return nil, err
	}

	refusal := workloads.Refusal{Claim: claim, Reason: apiwire.Reason(body.Reason), Message: ""}
	if body.Message != nil {
		refusal.Message = *body.Message
	}

	err = h.workloads.Refuse(ctx, refusal)
	if err != nil {
		return nil, failure(err, "RefusalNotAccepted")
	}

	return RefuseInstance200JSONResponse{}, nil
}

// ReportInstanceOutcome stores how the main process of a claimed instance ended.
func (h *Handler) ReportInstanceOutcome(
	ctx context.Context, request ReportInstanceOutcomeRequestObject,
) (ReportInstanceOutcomeResponseObject, error) {
	body := request.Body

	claim, err := claimOf(ctx, request.Id, body.Run, body.Reservation)
	if err != nil {
		return nil, err
	}

	result, err := resultOf(body.Result)
	if err != nil {
		return nil, invalid()
	}

	err = h.workloads.RecordOutcome(ctx, workloads.OutcomeReport{Claim: claim, Result: result})
	if err != nil {
		return nil, failure(err, "OutcomeNotAccepted")
	}

	return ReportInstanceOutcome200JSONResponse{}, nil
}

// ConfirmInstanceEnd ends a claimed instance whose virtual machine is gone.
func (h *Handler) ConfirmInstanceEnd(
	ctx context.Context, request ConfirmInstanceEndRequestObject,
) (ConfirmInstanceEndResponseObject, error) {
	body := request.Body

	claim, err := claimOf(ctx, request.Id, body.Run, body.Reservation)
	if err != nil {
		return nil, err
	}

	result, err := resultOf(body.Result)
	if err != nil {
		return nil, invalid()
	}

	err = h.workloads.ConfirmEnd(ctx, workloads.EndReport{
		Claim: claim, Result: result, CreationMarker: body.CreationMarker,
	})
	if err != nil {
		return nil, failure(err, "EndNotAccepted")
	}

	return ConfirmInstanceEnd200JSONResponse{}, nil
}

// AppendInstanceOutput stores one part of an output stream of a claimed instance.
func (h *Handler) AppendInstanceOutput(
	ctx context.Context, request AppendInstanceOutputRequestObject,
) (AppendInstanceOutputResponseObject, error) {
	params := request.Params

	claim, err := claimOf(ctx, request.Id, params.Run, params.Reservation)
	if err != nil {
		return nil, err
	}

	if !params.Stream.Valid() || params.Offset < 0 {
		return nil, invalid()
	}

	answer, err := h.workloads.StoreOutput(ctx, workloads.OutputPart{
		InstanceID: claim.InstanceID, WorkerID: claim.WorkerID,
		Run: claim.Run, Reservation: claim.Reservation,
		Stream: workloads.Stream(apiwire.Reason(string(params.Stream))),
		Offset: int64(params.Offset), Size: 0, Digest: params.Digest,
	}, request.Body)
	if err != nil {
		return nil, failure(err, "")
	}

	return AppendInstanceOutput200JSONResponse{
		NextOffset: int(answer.NextOffset), Stop: answer.Stop,
	}, nil
}

// StoreInstancePatch stores the workspace patch of a claimed instance.
func (h *Handler) StoreInstancePatch(
	ctx context.Context, request StoreInstancePatchRequestObject,
) (StoreInstancePatchResponseObject, error) {
	params := request.Params

	claim, err := claimOf(ctx, request.Id, params.Run, params.Reservation)
	if err != nil {
		return nil, err
	}

	upload := workloads.PatchUpload{Claim: claim, Digest: params.Digest}

	// Before the longer limit, so that nobody else can hold a request open longer.
	err = h.patches.AdmitPatch(ctx, upload)
	if err != nil {
		return nil, failure(err, "")
	}

	err = allowPatchUpload(ctx)
	if err != nil {
		return nil, err
	}

	err = h.patches.StorePatch(ctx, upload, request.Body)
	if err != nil {
		return nil, failure(err, "")
	}

	return StoreInstancePatch200JSONResponse{}, nil
}

// allowPatchUpload gives the request of a patch its longer limit to arrive.
func allowPatchUpload(ctx context.Context) error {
	control, ok := ctx.Value(controlKey{}).(*http.ResponseController)
	if !ok {
		return errNoControl
	}

	until := time.Now().Add(patchUploadLimit)

	// The server's limit to write an answer runs from the request's start, and
	// would reset the request while its body still arrives.
	return errors.Join(
		control.SetReadDeadline(until),
		control.SetWriteDeadline(until.Add(httpserver.Timeout)),
	)
}

// ReadWorkloadInstanceInput sends the whole input of a claimed instance to the
// worker that holds its claim.
func (h *Handler) ReadWorkloadInstanceInput(
	ctx context.Context, request ReadWorkloadInstanceInputRequestObject,
) (ReadWorkloadInstanceInputResponseObject, error) {
	claim, err := claimOf(ctx, request.Id, request.Params.Run, request.Params.Reservation)
	if err != nil {
		return nil, err
	}

	data, err := h.workloads.ReadInput(ctx, claim)

	switch {
	case errors.Is(err, workloads.ErrNoInput), errors.Is(err, workloads.ErrContentDamaged):
		return nil, problemdetails.New(http.StatusGone, "ContentDamaged",
			"the input is gone or damaged")
	case err != nil:
		return nil, failure(err, "InputNotAccepted")
	}

	return ReadWorkloadInstanceInput200ApplicationoctetStreamResponse{
		Body: bytes.NewReader(data), ContentLength: int64(len(data)),
	}, nil
}

// claimOf reads the claim that the worker of the certificate makes of the instance
// that a request names. The instance's ID needs its prefix.
func claimOf(
	ctx context.Context, instance string, run, reservation int,
) (workloads.Claim, error) {
	workerID, err := workerOf(ctx)
	if err != nil {
		return workloads.Claim{}, err
	}

	instanceID, instanceErr := typeid.Parse("workload_instance", instance)
	claim := workloads.Claim{
		InstanceID: instanceID, WorkerID: workerID,
		Run: int64(run), Reservation: int64(reservation),
	}

	if instanceErr != nil || instanceID != instance || run < 1 || reservation < 1 {
		return claim, invalid()
	}

	return claim, nil
}

func invalid() error {
	return problemdetails.New(http.StatusBadRequest, "InvalidRequest",
		"the request isn't valid")
}

// failure answers an error of the module. refused is the code for a sender that
// doesn't hold the instance. An error without an answer here is a failure of the
// server.
func failure(err error, refused string) error {
	for _, known := range []struct {
		err          error
		status       int
		code, detail string
	}{
		{workloads.ErrRunSuperseded, http.StatusConflict, "RunSuperseded", err.Error()},
		{workloads.ErrRemoved, http.StatusForbidden, "WorkerRemoved", "somebody removed it"},
		{workloads.ErrClaimRefused, http.StatusConflict, refused, err.Error()},
		{workloads.ErrWorkloadNotFound, http.StatusNotFound, notFound, unknownInstance},
		{workloads.ErrImageNotResolved, http.StatusConflict, "ImageNotResolved", err.Error()},
		{workloads.ErrNameInUse, http.StatusConflict, "NameInUse", "another worker has this name"},
		{workloads.ErrOutputRefused, http.StatusConflict, "OutputNotAccepted", "not this instance's output"},
		{workloads.ErrOutputConflict, http.StatusConflict, "OutputConflict", "the offset doesn't fit"},
		{workloads.ErrPatchRefused, http.StatusConflict, "PatchNotAccepted", "not this instance's patch"},
		{workloads.ErrPatchConflict, http.StatusConflict, "PatchConflict", "another patch is stored"},
		{workloads.ErrContentTooLarge, http.StatusRequestEntityTooLarge, "RequestTooLarge", "too large"},
		{workloads.ErrContentSize, http.StatusBadRequest, "ContentSizeMismatch", "the part has no bytes"},
		{workloads.ErrContentDigest, http.StatusBadRequest, "ContentDigestMismatch", "not the digest"},
		{workloads.ErrContentStoreFull, http.StatusInsufficientStorage, "ContentStoreFull", "full"},
		{
			workloads.ErrContentStoreUnavailable, http.StatusServiceUnavailable,
			"ContentStoreUnavailable", "the content store can't be reached",
		},
		{context.Canceled, http.StatusServiceUnavailable, "Cancelled", "the request was cancelled"},
	} {
		if errors.Is(err, known.err) {
			return problemdetails.New(known.status, known.code, known.detail)
		}
	}

	return err
}

// reportOf reads a report that fits its schema.
func reportOf(message api.WorkerReport) (workloads.Report, error) {
	var (
		report                    workloads.Report
		total, available, reserve error
	)

	ready, labels := message.Conditions[0], message.Labels
	report.Version = message.Version
	report.Run, report.Sequence = int64(message.Run), message.Sequence
	report.OS, report.Architecture = labels.Os, labels.Architecture
	report.Hypervisor, report.NotReadyReason = labels.Hypervisor, ready.Reason
	report.Capacity.CPUs = message.Capacity.Cpus
	report.Capacity.Workloads = message.Capacity.Workloads
	report.Allocatable.CPUs = message.Allocatable.Cpus
	report.Allocatable.Workloads = message.Allocatable.Workloads
	report.Capacity.MemoryBytes, total = bytesize.ParseBytes(message.Capacity.Memory)
	report.Allocatable.MemoryBytes, available = bytesize.ParseBytes(message.Allocatable.Memory)
	report.OverheadMemoryBytes, reserve = bytesize.ParseBytes(message.WorkloadOverhead.Memory)
	report.Complete = message.Complete != nil && *message.Complete

	if message.IsolationLevel != nil {
		report.IsolationLevel = string(*message.IsolationLevel)
	}

	if message.Control != nil {
		report.Control = new(int64(*message.Control))
	}

	instances, err := instancesOf(message.Instances)
	report.Instances = instances

	// A worker that isn't ready says why, and a ready one has no reason.
	if (ready.Status == api.WorkerReportConditionStatusTrue) != (ready.Reason == "") {
		err = errors.Join(err, invalid())
	}

	return report, errors.Join(err, total, available, reserve)
}

func instancesOf(entries *[]api.WorkerReportInstance) ([]workloads.InstanceReport, error) {
	if entries == nil {
		return nil, nil
	}

	var failed error

	instances := make([]workloads.InstanceReport, 0, len(*entries))

	for _, entry := range *entries {
		started, err := timeOf(entry.StartedAt)
		failed = errors.Join(failed, err)

		instance := workloads.InstanceReport{
			ID: entry.Id, Reservation: int64(entry.Reservation),
			Phase:     workloads.Phase(apiwire.Reason(string(entry.Phase))),
			StartedAt: started, Progress: nil,
		}
		if entry.Progress != nil {
			instance.Progress = new(int64(*entry.Progress))
		}

		instances = append(instances, instance)
	}

	return instances, failed
}

// answerOf is empty only for a replaced report, because a worker reads an empty
// answer as that. Every other one has the control number, also 0.
func answerOf(answer workloads.Answer) ReportWorker200JSONResponse {
	var message ReportWorker200JSONResponse

	if answer.Replaced {
		return message
	}

	message.Control = new(int(answer.Control))

	if len(answer.Reserved) > 0 {
		offers := make([]api.WorkerReservation, 0, len(answer.Reserved))
		for _, offer := range answer.Reserved {
			offers = append(offers, api.WorkerReservation{
				Instance: offer.InstanceID, Reservation: int(offer.Reservation),
			})
		}

		message.Reservations = &offers
	}

	if len(answer.Stops) > 0 {
		stops := make([]api.WorkerStop, 0, len(answer.Stops))
		for _, stop := range answer.Stops {
			stops = append(stops, api.WorkerStop{
				Instance: stop.InstanceID, Reservation: int(stop.Reservation),
				Reason:           apiwire.Code(stop.Reason),
				TerminationGrace: strconv.Itoa(int(stop.Grace/time.Second)) + "s",
				Unknown:          stop.Unknown,
			})
		}

		message.Stops = &stops
	}

	return message
}

// resultOf reads a result with an exit code or a reason, and an end of the main
// process only with its start.
func resultOf(message api.InstanceResult) (workloads.Result, error) {
	var startedErr, finishedErr error

	result := workloads.Result{
		ExitCode: message.ExitCode, Reason: "",
		StartedAt: time.Time{}, FinishedAt: time.Time{},
		Stdout: workloads.ResultStream{
			Size: int64(message.Stdout.Size), Missing: message.Stdout.Missing,
		},
		Stderr: workloads.ResultStream{
			Size: int64(message.Stderr.Size), Missing: message.Stderr.Missing,
		},
	}
	if message.Reason != nil {
		result.Reason = apiwire.Reason(*message.Reason)
	}

	result.StartedAt, startedErr = timeOf(message.StartedAt)
	result.FinishedAt, finishedErr = timeOf(message.FinishedAt)

	err := errors.Join(startedErr, finishedErr)
	if result.ExitCode == nil && result.Reason == "" ||
		result.StartedAt.IsZero() && !result.FinishedAt.IsZero() {
		err = errors.Join(err, invalid())
	}

	return result, err
}

// timeOf reads a time in RFC 3339 that a message may leave out.
func timeOf(text *string) (time.Time, error) {
	if text == nil {
		return time.Time{}, nil
	}

	instant, err := time.Parse(time.RFC3339Nano, *text)

	return instant, errors.Join(err)
}

// stamp writes a time in RFC 3339, and leaves out one that isn't set.
func stamp(instant time.Time) *string {
	if instant.IsZero() {
		return nil
	}

	return new(instant.UTC().Format(time.RFC3339Nano))
}

// optional leaves an empty text out of an answer.
func optional(text string) *string {
	if text == "" {
		return nil
	}

	return &text
}

// workspaceOf is where a workspace's files come from, as the worker reads it.
func workspaceOf(workspace *workloads.JobWorkspace) *api.WorkloadWorkspace {
	if workspace == nil || workspace.Git == nil {
		return nil
	}

	git := workspace.Git

	return &api.WorkloadWorkspace{Git: api.WorkloadWorkspaceGit{
		Repository: git.Repository, Ref: optional(git.Ref), Branch: optional(git.Branch),
		CreateBranch: &git.CreateBranch,
	}}
}
