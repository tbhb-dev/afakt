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
	// imageField names the image of a create in a problem.
	imageField = "containers[0].image"
)

const (
	// allowPrivateField names the private targets of a create in a problem.
	allowPrivateField = "allowPrivate"
)

var digestSpelling = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// errRecord means that a stored record can't be read. The decoder's own error
// could quote a command or the name of a secret.
var errRecord = errors.New("a stored workload record can't be read")

// CreateWorkload records a workload and its first instance.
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

// GetWorkloadInstance returns one instance of a workload.
func (h *Handler) GetWorkloadInstance(
	ctx context.Context, request GetWorkloadInstanceRequestObject,
) (GetWorkloadInstanceResponseObject, error) {
	workloadID, instanceID, err := instanceOf(request.Id, request.Instance)
	if err != nil {
		return nil, err
	}

	view, err := h.view(ctx, workloadID, instanceID)

	return GetWorkloadInstance200JSONResponse(view), err
}

// StopWorkloadInstance stops one instance, and returns it as it is then.
func (h *Handler) StopWorkloadInstance(
	ctx context.Context, request StopWorkloadInstanceRequestObject,
) (StopWorkloadInstanceResponseObject, error) {
	workloadID, instanceID, err := instanceOf(request.Id, request.Instance)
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

	err = h.workloads.StopInstance(ctx, workloadID, instanceID, grace)
	if err != nil {
		return nil, failure(err)
	}

	view, err := h.view(ctx, workloadID, instanceID)

	return StopWorkloadInstance200JSONResponse(view), err
}

// ReadWorkloadOutput returns stored bytes of one output stream.
func (h *Handler) ReadWorkloadOutput(
	ctx context.Context, request ReadWorkloadOutputRequestObject,
) (ReadWorkloadOutputResponseObject, error) {
	workloadID, instanceID, err := instanceOf(request.Id, request.Instance)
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
		ProjectID: "", WorkloadID: workloadID, InstanceID: instanceID,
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
	ctx context.Context, workloadID, instanceID string,
) (api.WorkloadInstance, error) {
	instance, err := h.workloads.GetInstance(ctx, workloadID, instanceID)
	if err != nil {
		return api.WorkloadInstance{}, failure(err)
	}

	return instanceView(instance, time.Now())
}

// instanceOf reads the IDs of an instance's path, with or without their prefixes.
func instanceOf(workload, instance string) (string, string, error) {
	workloadID, workloadErr := typeid.Parse("workload", workload)

	instanceID, instanceErr := typeid.Parse("workload_instance", instance)
	if workloadErr != nil || instanceErr != nil {
		return "", "", invalid()
	}

	return workloadID, instanceID, nil
}

func invalid() error {
	return problemdetails.New(http.StatusBadRequest, "InvalidRequest",
		"the request isn't valid")
}

// badField answers an error that one field of a create is to blame for, or nil.
func badField(err error) error {
	if unresolved, ok := errors.AsType[*workloads.ImageUnresolvedError](err); ok {
		return problemdetails.New(http.StatusUnprocessableEntity, "ImageNotResolved",
			unresolved.Error(), problemdetails.Field{Name: imageField, Detail: unresolved.Reason})
	}

	if errors.Is(err, workloads.ErrImageReference) {
		return problemdetails.New(http.StatusBadRequest, "InvalidRequest", err.Error(),
			problemdetails.Field{Name: imageField, Detail: "can't be read"})
	}

	if errors.Is(err, workloads.ErrPrivateTarget) {
		return problemdetails.New(http.StatusBadRequest, "InvalidRequest",
			allowPrivateField+" "+err.Error(),
			problemdetails.Field{Name: allowPrivateField, Detail: "isn't such a target"})
	}

	return nil
}

// failure answers an error of the module. An error without an answer here is a
// failure of the server.
func failure(err error) error {
	problem := badField(err)
	if problem != nil {
		return problem
	}

	for _, known := range []struct {
		err          error
		status       int
		code, detail string
	}{
		{workloads.ErrInvalidWorkload, http.StatusBadRequest, "InvalidRequest", err.Error()},
		{workloads.ErrWorkloadNotFound, http.StatusNotFound, "NotFound", "no such workload or instance"},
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
		Containers: nil, LLMProfile: "", Credentials: nil, AllowPrivate: nil,
	}
	if spec.LlmProfile != nil {
		job.LLMProfile = *spec.LlmProfile
	}

	for _, container := range spec.Containers {
		var image string // The module writes the default.
		if container.Image != nil {
			image = *container.Image
		}

		made := workloads.JobContainer{
			Name: container.Name, Image: image, Command: container.Command,
			StdinContent: nil,
		}
		if ref := container.StdinContent; ref != nil {
			made.StdinContent = &workloads.ContentRef{
				ID: ref.Id, Size: int64(ref.Size), Digest: ref.Digest,
			}
		}

		job.Containers = append(job.Containers, made)
	}

	if spec.AllowPrivate != nil {
		job.AllowPrivate = *spec.AllowPrivate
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

	view.Id, view.FirstInstanceID = record.ID, record.FirstInstanceID
	view.Name, view.Reason = optional(record.Name), optional(apiwire.Code(record.Reason))
	view.State = api.WorkloadState(apiwire.Code(string(record.State)))
	view.Spec.Type = api.WorkloadSpecType(apiwire.Code(job.Type))
	view.Spec.Resources = api.WorkloadResources{
		Vcpus: job.Resources.VCPUs, Memory: job.Resources.Memory,
	}
	view.Spec.LlmProfile = optional(job.LLMProfile)
	view.Status.Images = make([]api.WorkloadImage, 0, len(job.Containers))

	if len(job.AllowPrivate) > 0 {
		view.Spec.AllowPrivate = &job.AllowPrivate
	}

	view.Spec.Containers = make([]api.WorkloadContainer, 0, len(job.Containers))

	for _, container := range job.Containers {
		shown := api.WorkloadContainer{
			Name: container.Name, Image: new(container.Image), Command: container.Command,
			StdinContent: nil,
		}
		if container.StdinContent != nil {
			shown.StdinContent = new(contentRef(*container.StdinContent))
		}

		view.Spec.Containers = append(view.Spec.Containers, shown)
		view.Status.Images = append(view.Status.Images, api.WorkloadImage{
			Name: container.Name, Digest: record.ImageDigest,
		})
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

// instanceView is an instance as the API shows it at now. A value that the instance
// doesn't have is left out.
func instanceView(instance workloads.Instance, now time.Time) (api.WorkloadInstance, error) {
	var view api.WorkloadInstance

	if json.Unmarshal([]byte(instance.Command), &view.Command) != nil {
		return view, errRecord
	}

	view.Id, view.WorkloadID = instance.ID, instance.WorkloadID
	view.CreatedAt = instance.CreatedAt.UTC().Format(time.RFC3339Nano)
	view.Exclusive, view.ExclusiveText = instance.Exclusive, instance.ExclusiveText
	view.State = api.WorkloadInstanceState(apiwire.Code(string(instance.State)))
	view.Stdout = api.WorkloadOutputState(apiwire.Code(string(instance.Stdout.State())))
	view.Stderr = api.WorkloadOutputState(apiwire.Code(string(instance.Stderr.State())))
	view.OutputMissing = instance.OutputMissing
	view.WorkerID, view.ExitCode = optional(instance.WorkerID), instance.ExitCode
	view.StopReason = optional(apiwire.Code(instance.StopReason))
	view.Reason = optional(apiwire.Code(instance.Reason))
	view.ReservedAt, view.ClaimedAt = stamp(instance.ReservedAt), stamp(instance.ClaimedAt)
	view.StartedAt, view.FinishedAt = stamp(instance.StartedAt), stamp(instance.FinishedAt)
	view.EndedAt, view.StopRequestedAt = stamp(instance.EndedAt), stamp(instance.StopRequestedAt)

	if instance.Reservation > 0 {
		view.Reservation = new(int(instance.Reservation))
	}

	if instance.Outcome != "" {
		view.Outcome = new(api.WorkloadInstanceOutcome(apiwire.Code(string(instance.Outcome))))
	}

	if instance.ActiveDeadline > 0 {
		view.ActiveDeadline = new(instance.ActiveDeadline.String())
	}

	if instance.Unreachable(now) {
		view.Unreachable = new(true)
	}

	showRefusal(&view, instance)

	return view, nil
}

// showRefusal adds why a worker didn't take the instance, and when the next try is
// due. An instance whose reservation the server took back shows as one that waits,
// without the reservation.
func showRefusal(view *api.WorkloadInstance, instance workloads.Instance) {
	if instance.State == workloads.InstanceWithdrawn {
		view.State = api.WorkloadInstanceStateWaiting
		view.WorkerID, view.Reservation, view.ReservedAt = nil, nil, nil
	}

	if view.State == api.WorkloadInstanceStateWaiting {
		view.RetryAfter = stamp(instance.RetryAfter)
	}

	waited := view.State == api.WorkloadInstanceStateWaiting ||
		instance.State == workloads.InstanceEnded
	if waited && instance.RefusalReason != "" {
		view.Refusal = &api.WorkloadInstanceRefusal{
			WorkerName: instance.RefusedBy, Reason: apiwire.Code(instance.RefusalReason),
			Message: optional(instance.RefusalMessage), Count: instance.Refusals,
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
