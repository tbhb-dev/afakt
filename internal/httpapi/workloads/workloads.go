// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	"go.tbhb.dev/afakt/internal/platform/typeid"
	api "go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	// lifetime is the time to live of each workload, until a caller can set one.
	lifetime = 24 * time.Hour
	// maxRead is the most bytes of output that one read returns.
	maxRead = 1 << 20
)

var digestSpelling = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// errRecord means that a stored record can't be read. The decoder's own error
// could quote a command or the name of a secret.
var errRecord = errors.New("a stored workload record can't be read")

// CreateWorkload records a workload and its first start.
func (h *Handler) CreateWorkload(
	ctx context.Context, request CreateWorkloadRequestObject,
) (CreateWorkloadResponseObject, error) {
	record, err := h.workloads.CreateWorkload(ctx, workloads.CreateWorkloadRequest{
		ProjectID: "", Name: "", TTL: lifetime, Spec: jobOf(*request.Body),
		// The API has no request key yet, so each request is a new one.
		RequestKey: typeid.Suffix(time.Now(), idbytes.New()),
	})
	if err != nil {
		return nil, failure(err)
	}

	view, err := workloadView(record)
	if err != nil {
		return nil, err
	}

	return CreateWorkload201JSONResponse{
		Body: view,
		Headers: CreateWorkload201ResponseHeaders{
			Location: "/api/v1/workloads/" + strings.TrimPrefix(record.ID, "workload_"),
		},
	}, nil
}

// ListWorkloads returns one page of the project's workloads.
func (h *Handler) ListWorkloads(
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
		return nil, failure(err)
	}

	items := make([]api.WorkloadSummary, 0, len(page.Workloads))
	result := ListWorkloads200JSONResponse{Workloads: items, Total: page.Total, NextAfter: nil}

	for _, item := range page.Workloads {
		result.Workloads = append(result.Workloads, api.WorkloadSummary{
			Id:        item.ID,
			Image:     item.Image,
			Phase:     api.WorkloadSummaryPhase(item.Phase),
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

// GetWorkload returns one workload.
func (h *Handler) GetWorkload(
	ctx context.Context, request GetWorkloadRequestObject,
) (GetWorkloadResponseObject, error) {
	id, err := typeid.Parse("workload", request.Id)
	if err != nil {
		return nil, invalid()
	}

	record, err := h.workloads.GetWorkload(ctx, id)
	if err != nil {
		return nil, failure(err)
	}

	view, err := workloadView(record)

	return GetWorkload200JSONResponse(view), err
}

// GetWorkloadStart returns one start of a workload.
func (h *Handler) GetWorkloadStart(
	ctx context.Context, request GetWorkloadStartRequestObject,
) (GetWorkloadStartResponseObject, error) {
	workloadID, startID, err := startOf(request.Id, request.Start)
	if err != nil {
		return nil, err
	}

	view, err := h.view(ctx, workloadID, startID)

	return GetWorkloadStart200JSONResponse(view), err
}

// StopWorkloadStart stops one start, and returns it as it is then.
func (h *Handler) StopWorkloadStart(
	ctx context.Context, request StopWorkloadStartRequestObject,
) (StopWorkloadStartResponseObject, error) {
	workloadID, startID, err := startOf(request.Id, request.Start)
	if err != nil {
		return nil, err
	}

	grace := workloads.DefaultTerminationGrace
	if request.Body != nil && request.Body.TerminationGrace != nil {
		grace, err = time.ParseDuration(*request.Body.TerminationGrace)
		if err != nil {
			return nil, invalid()
		}
	}

	err = h.workloads.StopStart(ctx, workloadID, startID, grace)
	if err != nil {
		return nil, failure(err)
	}

	view, err := h.view(ctx, workloadID, startID)

	return StopWorkloadStart200JSONResponse(view), err
}

// ReadWorkloadOutput returns stored bytes of one output stream.
func (h *Handler) ReadWorkloadOutput(
	ctx context.Context, request ReadWorkloadOutputRequestObject,
) (ReadWorkloadOutputResponseObject, error) {
	workloadID, startID, err := startOf(request.Id, request.Start)
	if err != nil {
		return nil, err
	}

	offset, offsetErr := strconv.ParseInt(request.Params.Offset, 10, 64)

	size, sizeErr := strconv.ParseInt(request.Params.Size, 10, 64)
	if offsetErr != nil || sizeErr != nil || offset < 0 || size < 1 || size > maxRead ||
		!request.Stream.Valid() {
		return nil, invalid()
	}

	slice, err := h.workloads.ReadOutput(ctx, workloads.OutputQuery{
		ProjectID: "", WorkloadID: workloadID, StartID: startID,
		Stream: workloads.Stream(apiwire.Reason(string(request.Stream))),
		Offset: offset, Size: size,
	})
	if err != nil {
		return nil, failure(err)
	}

	return ReadWorkloadOutput200ApplicationoctetStreamResponse{
		Body: bytes.NewReader(slice.Data), ContentLength: int64(len(slice.Data)),
		Headers: ReadWorkloadOutput200ResponseHeaders{
			AfaktOutputEnd:   slice.End,
			AfaktOutputState: api.WorkloadOutputState(apiwire.Code(string(slice.State))),
			ContentLength:    int64(len(slice.Data)),
		},
	}, nil
}

// CreateWorkloadInput stores the input that a later workload refers to.
func (h *Handler) CreateWorkloadInput(
	ctx context.Context, request CreateWorkloadInputRequestObject,
) (CreateWorkloadInputResponseObject, error) {
	size, err := strconv.ParseInt(request.Params.Size, 10, 64)
	if err != nil || size < 0 || !digestSpelling.MatchString(request.Params.Digest) {
		return nil, invalid()
	}

	ref, err := h.workloads.StoreInput(ctx, size, request.Params.Digest, request.Body)
	if err != nil {
		return nil, failure(err)
	}

	return CreateWorkloadInput201JSONResponse(contentRef(ref)), nil
}

func contentRef(ref workloads.ContentRef) api.WorkloadContentRef {
	return api.WorkloadContentRef{Id: ref.ID, Size: int(ref.Size), Digest: ref.Digest}
}

func (h *Handler) view(
	ctx context.Context, workloadID, startID string,
) (api.WorkloadStart, error) {
	start, err := h.workloads.GetStart(ctx, workloadID, startID)
	if err != nil {
		return api.WorkloadStart{}, failure(err)
	}

	return startView(start, time.Now())
}

// startOf reads the IDs of a start's path, with or without their prefixes.
func startOf(workload, start string) (string, string, error) {
	workloadID, workloadErr := typeid.Parse("workload", workload)

	startID, startErr := typeid.Parse("workload_start", start)
	if workloadErr != nil || startErr != nil {
		return "", "", invalid()
	}

	return workloadID, startID, nil
}

func invalid() error {
	return problemdetails.New(http.StatusBadRequest, "InvalidRequest",
		"the request isn't valid")
}

// failure answers an error of the module. An error without an answer here is a
// failure of the server.
func failure(err error) error {
	for _, known := range []struct {
		err          error
		status       int
		code, detail string
	}{
		{workloads.ErrInvalidWorkload, http.StatusBadRequest, "InvalidRequest", err.Error()},
		{workloads.ErrImageNotResolved, http.StatusBadRequest, "ImageDigestRequired", err.Error()},
		{workloads.ErrWorkloadNotFound, http.StatusNotFound, "NotFound", "no such workload or start"},
		{workloads.ErrWorkloadNameInUse, http.StatusConflict, "NameInUse", "the name is in use"},
		{
			workloads.ErrContentNotAvailable, http.StatusUnprocessableEntity,
			"ContentNotAvailable", "no stored input has the ID, size and digest of stdinContent",
		},
		{
			workloads.ErrContentTooLarge, http.StatusRequestEntityTooLarge,
			"ContentTooLarge", "an input has at most 8 MiB",
		},
		{
			workloads.ErrContentSize, http.StatusBadRequest,
			"ContentSizeMismatch", "the body doesn't have that length",
		},
		{
			workloads.ErrContentDigest, http.StatusBadRequest,
			"ContentDigestMismatch", "the body doesn't have that digest",
		},
		{
			workloads.ErrContentBusy, http.StatusTooManyRequests,
			"ContentWritesBusy", "the server is storing other inputs, so try again",
		},
		{
			workloads.ErrContentStoreFull, http.StatusInsufficientStorage,
			"ContentStoreFull", "the content store has no room",
		},
		{
			workloads.ErrOutputOffset, http.StatusRequestedRangeNotSatisfiable,
			"OutputOffsetPastEnd", "the offset is past what's stored",
		},
		{
			workloads.ErrContentDamaged, http.StatusInternalServerError, "ContentDamaged",
			"a part of the output is damaged or gone",
		},
		{
			workloads.ErrContentStoreUnavailable, http.StatusServiceUnavailable,
			"ContentStoreUnavailable", "the content store can't be reached",
		},
		{context.Canceled, http.StatusServiceUnavailable, "Cancelled", "the request was cancelled"},
		{context.DeadlineExceeded, http.StatusGatewayTimeout, "Timeout", "it took too long"},
	} {
		if errors.Is(err, known.err) {
			return problemdetails.New(known.status, known.code, known.detail)
		}
	}

	return err
}

// jobOf is a spec of the API as the module has it.
func jobOf(spec api.WorkloadSpec) workloads.JobSpec {
	job := workloads.JobSpec{
		Type: apiwire.Reason(string(spec.Type)),
		Resources: workloads.JobResources{
			VCPUs: spec.Resources.Vcpus, Memory: spec.Resources.Memory,
		},
		Containers: nil, LLMProfile: "", Credentials: nil,
	}
	if spec.LlmProfile != nil {
		job.LLMProfile = *spec.LlmProfile
	}

	for _, container := range spec.Containers {
		made := workloads.JobContainer{
			Name: container.Name, Image: container.Image, Command: container.Command,
			StdinContent: nil,
		}
		if ref := container.StdinContent; ref != nil {
			made.StdinContent = &workloads.ContentRef{
				ID: ref.Id, Size: int64(ref.Size), Digest: ref.Digest,
			}
		}

		job.Containers = append(job.Containers, made)
	}

	if spec.Credentials != nil {
		for _, credential := range *spec.Credentials {
			job.Credentials = append(job.Credentials, workloads.CredentialReference{
				Name: credential.Name,
				GitHubPersonalAccessToken: workloads.GitHubPersonalAccessToken{
					SecretName: credential.GithubPersonalAccessToken.SecretName,
				},
			})
		}
	}

	return job
}

// workloadView is a workload as the API shows it.
func workloadView(record workloads.WorkloadRecord) (api.Workload, error) {
	var (
		view api.Workload
		job  workloads.JobSpec
	)

	if json.Unmarshal([]byte(record.Spec), &job) != nil {
		return view, errRecord
	}

	view.Id, view.FirstStartID = record.ID, record.FirstStartID
	view.Name, view.Reason = optional(record.Name), optional(apiwire.Code(record.Reason))
	view.State = api.WorkloadState(apiwire.Code(string(record.State)))
	view.Spec.Type = api.WorkloadSpecType(apiwire.Code(job.Type))
	view.Spec.Resources = api.WorkloadResources{
		Vcpus: job.Resources.VCPUs, Memory: job.Resources.Memory,
	}
	view.Spec.LlmProfile = optional(job.LLMProfile)
	view.Spec.Containers = make([]api.WorkloadContainer, 0, len(job.Containers))

	for _, container := range job.Containers {
		shown := api.WorkloadContainer{
			Name: container.Name, Image: container.Image, Command: container.Command,
			StdinContent: nil,
		}
		if container.StdinContent != nil {
			shown.StdinContent = new(contentRef(*container.StdinContent))
		}

		view.Spec.Containers = append(view.Spec.Containers, shown)
	}

	credentials := make([]api.WorkloadCredential, 0, len(job.Credentials))
	for _, reference := range job.Credentials {
		credentials = append(credentials, api.WorkloadCredential{
			Name: reference.Name,
			GithubPersonalAccessToken: api.GitHubPersonalAccessToken{
				SecretName: reference.GitHubPersonalAccessToken.SecretName,
			},
		})
	}

	if len(credentials) > 0 {
		view.Spec.Credentials = &credentials
	}

	return view, nil
}

// startView is a start as the API shows it at now. A value that the start
// doesn't have is left out.
func startView(start workloads.Start, now time.Time) (api.WorkloadStart, error) {
	var view api.WorkloadStart

	if json.Unmarshal([]byte(start.Command), &view.Command) != nil {
		return view, errRecord
	}

	view.Id, view.WorkloadID = start.ID, start.WorkloadID
	view.CreatedAt = start.CreatedAt.UTC().Format(time.RFC3339Nano)
	view.Exclusive, view.ExclusiveText = start.Exclusive, start.ExclusiveText
	view.State = api.WorkloadStartState(apiwire.Code(string(start.State)))
	view.Stdout = api.WorkloadOutputState(apiwire.Code(string(start.Stdout.State())))
	view.Stderr = api.WorkloadOutputState(apiwire.Code(string(start.Stderr.State())))
	view.OutputMissing = start.OutputMissing
	view.WorkerID, view.ExitCode = optional(start.WorkerID), start.ExitCode
	view.StopReason = optional(apiwire.Code(start.StopReason))
	view.Reason = optional(apiwire.Code(start.Reason))
	view.ReservedAt, view.ClaimedAt = stamp(start.ReservedAt), stamp(start.ClaimedAt)
	view.StartedAt, view.FinishedAt = stamp(start.StartedAt), stamp(start.FinishedAt)
	view.EndedAt, view.StopRequestedAt = stamp(start.EndedAt), stamp(start.StopRequestedAt)

	if start.Reservation > 0 {
		view.Reservation = new(int(start.Reservation))
	}

	if start.Outcome != "" {
		view.Outcome = new(api.WorkloadStartOutcome(apiwire.Code(string(start.Outcome))))
	}

	if start.ActiveDeadline > 0 {
		view.ActiveDeadline = new(start.ActiveDeadline.String())
	}

	if start.Unreachable(now) {
		view.Unreachable = new(true)
	}

	showRefusal(&view, start)

	return view, nil
}

// showRefusal adds why a worker didn't take the start, and when the next try is
// due. A start whose reservation the server took back shows as one that waits,
// without the reservation.
func showRefusal(view *api.WorkloadStart, start workloads.Start) {
	if start.State == workloads.StartWithdrawn {
		view.State = api.WorkloadStartStateWaiting
		view.WorkerID, view.Reservation, view.ReservedAt = nil, nil, nil
	}

	if view.State == api.WorkloadStartStateWaiting {
		view.RetryAfter = stamp(start.RetryAfter)
	}

	waited := view.State == api.WorkloadStartStateWaiting || start.State == workloads.StartEnded
	if waited && start.RefusalReason != "" {
		view.Refusal = &api.WorkloadStartRefusal{
			WorkerName: start.RefusedBy, Reason: apiwire.Code(start.RefusalReason),
			Message: optional(start.RefusalMessage), Count: start.Refusals,
		}
	}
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
