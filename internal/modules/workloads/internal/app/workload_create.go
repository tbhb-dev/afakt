// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// CreateWorkload records the workload and its first instance, then offers waiting
// work to an available worker. It records nothing if it can't tell whether a
// worker has weaker isolation, because the person has to hear that. The IDs are
// present after creation commits, even if the scheduling attempt fails. A retry
// with the same key recovers the IDs.
func (s *ReportService) CreateWorkload(
	ctx context.Context, request workloads.CreateWorkloadRequest,
) (workloads.CreatedWorkload, error) {
	var none workloads.CreatedWorkload

	imageDigest, err := checkCreate(request)
	if err != nil {
		return none, err
	}

	err = s.checkPlaceholderProviders(
		ctx,
		request.ProjectID,
		request.Spec.Credentials,
	)
	if err != nil {
		return none, err
	}

	record, instance, err := waitingWorkload(request, time.Now().UTC())
	if err != nil {
		return none, err
	}

	workers, err := s.store.ListWorkers(ctx)
	if err != nil {
		return none, err
	}

	created, err := s.store.CreateWorkload(ctx, record, instance, imageDigest)
	if err != nil {
		return none, err
	}

	created.WeakerIsolation = weakerIsolation(workers)

	for _, worker := range workers {
		if !hasRoom(worker, time.Now(), s.version) {
			continue
		}

		reserved, err := s.ReserveNext(ctx, worker.ID)
		if err != nil || reserved {
			return created, err
		}
	}

	return created, nil
}

// EarlierWorkload returns the workload that an earlier request with the same key and values
// made, so that a repeat keeps its IDs whatever has become of its image since. Without one, it
// fails with refusal. Like [ReportService.CreateWorkload], it states a weaker isolation level.
func (s *ReportService) EarlierWorkload(
	ctx context.Context, request workloads.CreateWorkloadRequest, refusal error,
) (workloads.CreatedWorkload, error) {
	_, instance, err := waitingWorkload(request, time.Now().UTC())
	if err != nil {
		return workloads.CreatedWorkload{}, err
	}

	created, err := s.store.EarlierWorkload(ctx, request.ProjectID, instance, refusal)
	if err != nil {
		return created, err
	}

	workers, err := s.store.ListWorkers(ctx)
	if err != nil {
		return workloads.CreatedWorkload{}, err
	}

	created.WeakerIsolation = weakerIsolation(workers)

	return created, nil
}

// Processors returns the CPU types of the registered workers, sorted and without repeats.
func (s *ReportService) Processors(ctx context.Context) ([]string, error) {
	workers, err := s.store.ListWorkers(ctx)
	if err != nil {
		return nil, err
	}

	var found []string

	for _, worker := range workers {
		if worker.Architecture != "" {
			found = append(found, worker.Architecture)
		}
	}

	slices.Sort(found)

	return slices.Compact(found), nil
}

// weakerIsolation is the level that a new workload's warning names, or empty. Any worker may get the start, now or
// after a failed try.
func weakerIsolation(workers []workloads.WorkerRecord) string {
	level := ""
	for _, worker := range workers {
		level = cmp.Or(level, worker.IsolationLevel)
	}

	return level
}

func checkCreate(request workloads.CreateWorkloadRequest) (string, error) {
	if request.Spec.Type != "job" || len(request.Spec.Containers) != 1 ||
		request.TTL <= 0 || request.RequestKey == "" ||
		request.Spec.Resources.VCPUs < 1 || request.Spec.Resources.Memory == "" {
		return "", workloads.ErrInvalidWorkload
	}

	container := request.Spec.Containers[0]
	if container.Stdin && container.StdinContent != nil {
		return "", &workloads.FieldError{
			Field: "containers[0].stdin", Detail: "excludes stdinContent",
		}
	}

	digest, pinned := workloads.ImageDigest(container.Image)
	if !pinned {
		return "", workloads.ErrImageNotResolved
	}

	err := checkCredentialReferences(request.Spec.Credentials)
	if err != nil {
		return "", err
	}

	return digest, workloads.CheckWorkspace(request.Spec.Workspace)
}

func checkCredentialReferences(refs []workloads.CredentialReference) error {
	names := make(map[string]bool, len(refs))
	envNames := make(map[string]bool)

	for i, ref := range refs {
		field := "credentials[" + strconv.Itoa(i) + "]"
		if ref.Name == "" || names[ref.Name] {
			return &workloads.CredentialFieldError{
				Field:  field + ".name",
				Reason: "must be present and unique",
			}
		}

		names[ref.Name] = true

		if ref.GitHubPersonalAccessToken.SecretName == "" {
			return &workloads.CredentialFieldError{
				Field:  field + ".githubPersonalAccessToken.secretName",
				Reason: "must name a secret",
			}
		}

		if ref.Placeholder != nil {
			err := ref.Placeholder.Check(field+".placeholder", envNames)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

func (s *ReportService) checkPlaceholderProviders(
	ctx context.Context, projectID string, refs []workloads.CredentialReference,
) error {
	for index, ref := range refs {
		if ref.Placeholder == nil {
			continue
		}

		if s.tokens == nil {
			return workloads.ErrCredentialsUnavailable
		}

		err := s.tokens.CheckGitHubPlaceholder(
			ctx,
			projectID,
			ref.GitHubPersonalAccessToken.SecretName,
		)
		if errors.Is(err, workloads.ErrInvalidWorkload) {
			return &workloads.CredentialFieldError{
				Field:  "credentials[" + strconv.Itoa(index) + "].placeholder.generate",
				Reason: "needs a stored github-token secret with the given name in this project",
			}
		}

		if err != nil {
			return err
		}
	}

	return nil
}

func waitingWorkload(
	request workloads.CreateWorkloadRequest, now time.Time,
) (workloads.WorkloadRecord, workloads.Instance, error) {
	var (
		record   workloads.WorkloadRecord
		instance workloads.Instance
	)

	spec, specErr := json.Marshal(request.Spec)
	asked, askedErr := json.Marshal(asRequested(request.Spec))
	command, commandErr := json.Marshal(request.Spec.Containers[0].Command)

	envelope, envelopeErr := json.Marshal(struct {
		Name string
		TTL  int64
		Spec string
	}{Name: request.Name, TTL: int64(request.TTL), Spec: string(asked)})
	if errors.Join(specErr, askedErr, commandErr, envelopeErr) != nil {
		// A decoder or encoder error can quote a command or credential reference.
		return record, instance, workloads.ErrInvalidWorkload
	}

	record.ID = typeid.New("workload", now, idbytes.New())
	record.ProjectID, record.Name, record.TTL = request.ProjectID, request.Name, request.TTL
	record.StdinContent = request.Spec.Containers[0].StdinContent
	record.Spec, record.CreatedAt, record.State, record.Revision = workloads.StoredSpec(
		spec,
	), now, workloads.WorkloadWaiting, 1

	instance.ID = typeid.New("workload_instance", now, idbytes.New())
	instance.WorkloadID, instance.ProjectID = record.ID, record.ProjectID
	instance.RequestNamespace, instance.RequestKey = workloads.APIRequests, request.RequestKey
	instance.RequestDigest = strings.TrimPrefix(domain.Digest(envelope), "sha256:")
	instance.CreatedAt, instance.Age, instance.Command = now, now, string(command)
	instance.State, instance.Revision = workloads.InstanceWaiting, 1

	return record, instance, nil
}

// asRequested is a spec as a retry of its request has it. A caller that stores the same
// input again gets another ID for it, so only the input's size and digest count.
func asRequested(spec workloads.JobSpec) workloads.JobSpec {
	spec.Containers = slices.Clone(spec.Containers)

	for i, container := range spec.Containers {
		if container.StdinContent != nil {
			same := *container.StdinContent
			same.ID = ""
			spec.Containers[i].StdinContent = &same
		}
	}

	return spec
}
