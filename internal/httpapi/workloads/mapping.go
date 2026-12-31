// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"encoding/json/v2"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	api "go.tbhb.dev/afakt/sdk/go/workloads"
)

func contentRef(ref workloads.ContentRef) api.WorkloadContentRef {
	return api.WorkloadContentRef{Id: ref.ID, Size: int(ref.Size), Digest: ref.Digest}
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
