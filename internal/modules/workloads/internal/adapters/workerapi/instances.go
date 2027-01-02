// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/bytesize"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

const outputMediaType = "application/octet-stream"

var (
	errDiskSize    = errors.New("invalid disk size")
	errDisk        = errors.New("unexpected disk")
	errClaimAnswer = errors.New("claim answer needs a receipt or an ended instance")
	errClaimStdin  = errors.New("claim receipt has both live and stored input")
	errStream      = errors.New("unknown output stream")
)

// Preparation reads the image and resources of a reserved instance.
func (c Client) Preparation(
	ctx context.Context,
	claim workloads.Claim,
) (workloads.Preparation, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	params := worker.GetInstancePreparationParams{
		Run: int(claim.Run), Reservation: int(claim.Reservation),
	}

	reply, err := receive(c.wire.GetInstancePreparationWithResponse(ctx, claim.InstanceID, &params))
	if err != nil {
		return workloads.Preparation{}, fmt.Errorf("read preparation: %w", err)
	}

	return readPreparation(*reply)
}

func readPreparation(reply worker.InstancePreparation) (workloads.Preparation, error) {
	result := workloads.Preparation{
		WorkloadID:     reply.WorkloadID,
		Image:          reply.Image,
		ImageDigest:    reply.ImageDigest,
		VCPUs:          reply.Resources.Vcpus,
		Memory:         reply.Resources.Memory,
		WorkspaceBytes: 0,
		ScratchBytes:   0,
	}

	for _, disk := range reply.Disks {
		size, err := bytesize.ParseBytes(disk.Size)
		if err != nil || size <= 0 {
			return workloads.Preparation{}, fmt.Errorf("%w for %q", errDiskSize, disk.Name)
		}

		switch {
		case disk.Name == worker.InstanceDiskNameWorkspace && result.WorkspaceBytes == 0:
			result.WorkspaceBytes = size
		case disk.Name == worker.InstanceDiskNameScratch && result.ScratchBytes == 0:
			result.ScratchBytes = size
		default:
			return workloads.Preparation{}, fmt.Errorf("%w %q", errDisk, disk.Name)
		}
	}

	return result, nil
}

// Reissue asks for what the supervisor of a claimed instance needs for the workload
// API: a token, the server's trust bundle, and the address.
func (c Client) Reissue(ctx context.Context, claim workloads.Claim) (handover.Access, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	body := worker.ReissueRequest{Run: int(claim.Run)}

	reply, err := receive(c.wire.ReissueWorkloadInstanceTokenWithResponse(
		ctx, claim.InstanceID, body,
	))
	if err != nil {
		return handover.Access{}, fmt.Errorf("ask for the supervisor's token: %w", err)
	}

	return handover.Access{
		Token: handover.NewToken(string(reply.Token)), TrustDomain: c.domain,
		TrustBundle: []byte(reply.TrustBundle), Origin: reply.WorkloadAPIOrigin,
	}, nil
}

// Claim returns the server's stored receipt or the disposition of an ended instance.
func (c Client) Claim(ctx context.Context, claim workloads.Claim) (workloads.ClaimAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	body := worker.InstanceClaimRequest{
		Run: int(claim.Run), Reservation: int(claim.Reservation),
	}

	reply, err := receive(c.wire.ClaimInstanceWithResponse(ctx, claim.InstanceID, body))
	if err != nil {
		return workloads.ClaimAnswer{}, fmt.Errorf("claim instance: %w", err)
	}

	return readClaim(*reply)
}

func readClaim(reply worker.InstanceClaimAnswer) (workloads.ClaimAnswer, error) {
	switch {
	case reply.Receipt != nil && reply.Ended == nil:
		receipt, err := readReceipt(*reply.Receipt)

		return workloads.ClaimAnswer{Receipt: receipt, Ended: nil}, err
	case reply.Receipt == nil && reply.Ended != nil:
		var empty workloads.Receipt

		return workloads.ClaimAnswer{
			Receipt: empty,
			Ended: &workloads.Disposition{
				Outcome: strings.ToLower(
					string(reply.Ended.Outcome),
				),
				Reason: value(reply.Ended.Reason),
			},
		}, nil
	default:
		return workloads.ClaimAnswer{}, errClaimAnswer
	}
}

func readReceipt(wire worker.InstanceClaimReceipt) (workloads.Receipt, error) {
	stdin := wire.Stdin != nil && *wire.Stdin
	if stdin && wire.StdinContent != nil {
		return workloads.Receipt{}, errClaimStdin
	}

	claimed, claimedErr := time.Parse(time.RFC3339, wire.ClaimedAt)
	deadline, deadlineErr := readTime(wire.Deadline)
	expires, expiresErr := readTime(wire.ExpiresAt)

	err := errors.Join(claimedErr, deadlineErr, expiresErr)
	if err != nil {
		return workloads.Receipt{}, fmt.Errorf("invalid time in claim receipt: %w", err)
	}

	return workloads.Receipt{
		Control: int64(wire.Control), Run: int64(wire.Run), ClaimedAt: claimed,
		Deadline: deadline, ExpiresAt: expires, Stopped: wire.Stopped,
		Command: wire.Command, LLMProfile: value(wire.LlmProfile),
		Workspace:    readWorkspace(wire.Workspace),
		Stdin:        stdin,
		StdinContent: readContent(wire.StdinContent),
	}, nil
}

func readContent(ref *worker.WorkloadContentRef) *workloads.ContentRef {
	if ref == nil {
		return nil
	}

	return &workloads.ContentRef{ID: ref.Id, Size: int64(ref.Size), Digest: ref.Digest}
}

func readWorkspace(wire *worker.WorkloadWorkspace) *workloads.JobWorkspace {
	if wire == nil {
		return nil
	}

	return &workloads.JobWorkspace{Git: &workloads.JobGit{
		Repository: wire.Git.Repository, Ref: value(wire.Git.Ref), Branch: value(wire.Git.Branch),
		CreateBranch: wire.Git.CreateBranch != nil && *wire.Git.CreateBranch,
	}}
}

func value(text *string) string {
	if text != nil {
		return *text
	}

	return ""
}

func readTime(text *string) (time.Time, error) {
	if text == nil {
		return time.Time{}, nil
	}

	at, err := time.Parse(time.RFC3339, *text)

	return at, errors.Join(err)
}

// Input reads the whole input of a claimed instance.
func (c Client) Input(ctx context.Context, claim workloads.Claim) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, inputTimeout)
	defer cancel()

	params := worker.ReadWorkloadInstanceInputParams{
		Run: int(claim.Run), Reservation: int(claim.Reservation),
	}

	reply, err := c.wire.ReadWorkloadInstanceInputWithResponse(ctx, claim.InstanceID, &params)
	if problem, ok := errors.AsType[*sdk.Error](err); ok {
		err = problemError(problem.Status, &problem.Problem)
	}

	if err != nil {
		return nil, fmt.Errorf("read the input: %w", err)
	}

	if reply == nil {
		return nil, errUnexpectedResponse
	}

	return readInputReply(*reply)
}

// readInputReply returns the bytes of an answer, or the error of its problem. A
// transport without the SDK's gives the problem in the answer.
func readInputReply(reply worker.ReadWorkloadInstanceInputResponse) ([]byte, error) {
	var problem *worker.Problem

	switch reply.StatusCode() {
	case http.StatusOK:
		return reply.Body, nil
	case http.StatusNotFound:
		problem = reply.ApplicationproblemJSON404
	case http.StatusConflict:
		problem = reply.ApplicationproblemJSON409
	case http.StatusGone:
		problem = reply.ApplicationproblemJSON410
	}

	return nil, problemError(reply.StatusCode(), problem)
}

// Refuse says why a worker cannot take a reserved instance.
func (c Client) Refuse(ctx context.Context, refusal workloads.Refusal) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	body := worker.InstanceRefusal{
		Run: int(refusal.Run), Reservation: int(refusal.Reservation),
		Reason: wireReason(refusal.Reason), Message: optionalText(refusal.Message),
	}

	_, err := receive(c.wire.RefuseInstanceWithResponse(ctx, refusal.InstanceID, body))

	return err
}

// Outcome sends the result of the main process while the machine is still held.
func (c Client) Outcome(ctx context.Context, report workloads.OutcomeReport) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	body := worker.InstanceOutcomeReport{
		Run: int(report.Run), Reservation: int(report.Reservation),
		Result: wireResult(report.Result),
	}

	_, err := receive(c.wire.ReportInstanceOutcomeWithResponse(ctx, report.InstanceID, body))

	return err
}

// End confirms that the virtual machine is gone.
func (c Client) End(ctx context.Context, report workloads.EndReport) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	body := worker.InstanceEndReport{
		Run: int(report.Run), Reservation: int(report.Reservation),
		CreationMarker: report.CreationMarker, Result: wireResult(report.Result),
		PatchFailure: wireFailure(report.PatchFailure),
	}

	_, err := receive(c.wire.ConfirmInstanceEndWithResponse(ctx, report.InstanceID, body))

	return err
}

// patchReply is the answer to a patch as [receive] reads it. Its 503 has another
// type, and any 503 is worth another try.
type patchReply struct {
	*worker.StoreInstancePatchResponse
}

// GetApplicationproblemJSON503 returns no problem.
func (patchReply) GetApplicationproblemJSON503() *worker.Problem { return nil }

// StorePatch sends the whole patch of an instance's workspace.
func (c Client) StorePatch(
	ctx context.Context, upload workloads.PatchUpload, body io.Reader,
) error {
	ctx, cancel := context.WithTimeout(ctx, patchTimeout)
	defer cancel()

	params := worker.StoreInstancePatchParams{
		Run: int(upload.Run), Reservation: int(upload.Reservation), Digest: upload.Digest,
	}

	reply, err := c.wire.StoreInstancePatchWithBodyWithResponse(
		ctx, upload.InstanceID, &params, outputMediaType, body,
	)

	_, err = receive(patchReply{reply}, err)
	if err != nil {
		return fmt.Errorf("store the patch: %w", err)
	}

	return nil
}

func wireFailure(failure workloads.PatchFailure) *worker.InstanceEndReportPatchFailure {
	if failure == "" {
		return nil
	}

	wire := worker.InstanceEndReportPatchFailure(wireReason(string(failure)))

	return &wire
}

// AppendOutput sends the raw bytes of one output part.
func (c Client) AppendOutput(
	ctx context.Context, part workloads.OutputPart, body io.Reader,
) (workloads.OutputAnswer, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	stream := worker.AppendInstanceOutputParamsStreamStdout

	switch part.Stream {
	case workloads.Stdout:
	case workloads.Stderr:
		stream = worker.AppendInstanceOutputParamsStreamStderr
	default:
		return workloads.OutputAnswer{}, fmt.Errorf("%w %q", errStream, part.Stream)
	}

	params := worker.AppendInstanceOutputParams{
		Run: int(part.Run), Reservation: int(part.Reservation),
		Offset: int(part.Offset), Stream: stream, Digest: part.Digest,
	}

	reply, err := receive(c.wire.AppendInstanceOutputWithBodyWithResponse(
		ctx, part.InstanceID, &params, outputMediaType, body,
	))
	if err != nil {
		return workloads.OutputAnswer{}, fmt.Errorf("append output: %w", err)
	}

	return workloads.OutputAnswer{NextOffset: int64(reply.NextOffset), Stop: reply.Stop}, nil
}

func wireResult(result workloads.Result) worker.InstanceResult {
	return worker.InstanceResult{
		ExitCode:   result.ExitCode,
		Reason:     optionalText(wireReason(result.Reason)),
		StartedAt:  stamp(result.StartedAt),
		FinishedAt: stamp(result.FinishedAt),
		Stdout: worker.InstanceStreamResult{
			Size:    int(result.Stdout.Size),
			Missing: result.Stdout.Missing,
		},
		Stderr: worker.InstanceStreamResult{
			Size:    int(result.Stderr.Size),
			Missing: result.Stderr.Missing,
		},
	}
}

func optionalText(text string) *string {
	if text == "" {
		return nil
	}

	return &text
}

func wireReason(reason string) string {
	var result strings.Builder

	for part := range strings.SplitSeq(reason, "-") {
		if part != "" {
			result.WriteString(strings.ToUpper(part[:1]))
			result.WriteString(part[1:])
		}
	}

	return result.String()
}
