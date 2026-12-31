// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"encoding/json/v2"
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// CreateWorkload records the workload and its first instance, then offers waiting
// work to an available worker. The IDs are present after creation commits, even
// if the scheduling attempt fails. A retry with the same key recovers the IDs.
func (s *ReportService) CreateWorkload(
	ctx context.Context, request workloads.CreateWorkloadRequest,
) (workloads.CreatedWorkload, error) {
	var none workloads.CreatedWorkload

	imageDigest, err := checkCreate(request)
	if err != nil {
		return none, err
	}

	record, instance, err := waitingWorkload(request, time.Now().UTC())
	if err != nil {
		return none, err
	}

	created, err := s.store.CreateWorkload(ctx, record, instance, imageDigest)
	if err != nil {
		return none, err
	}

	workers, err := s.store.ListWorkers(ctx)
	if err != nil {
		return created, err
	}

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
// fails with refusal.
func (s *ReportService) EarlierWorkload(
	ctx context.Context, request workloads.CreateWorkloadRequest, refusal error,
) (workloads.CreatedWorkload, error) {
	_, instance, err := waitingWorkload(request, time.Now().UTC())
	if err != nil {
		return workloads.CreatedWorkload{}, err
	}

	return s.store.EarlierWorkload(ctx, request.ProjectID, instance, refusal)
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

func checkCreate(request workloads.CreateWorkloadRequest) (string, error) {
	if request.Spec.Type != "job" || len(request.Spec.Containers) != 1 ||
		request.TTL <= 0 || request.RequestKey == "" ||
		request.Spec.Resources.VCPUs < 1 || request.Spec.Resources.Memory == "" {
		return "", workloads.ErrInvalidWorkload
	}

	digest, pinned := workloads.ImageDigest(request.Spec.Containers[0].Image)
	if !pinned {
		return "", workloads.ErrImageNotResolved
	}

	if !validCredentialReferences(request.Spec.Credentials) {
		return "", workloads.ErrInvalidWorkload
	}

	return digest, nil
}

// validCredentialReferences says whether each reference names a secret, under
// a name that no other one of the workload has.
func validCredentialReferences(refs []workloads.CredentialReference) bool {
	names := make(map[string]bool, len(refs))
	for _, ref := range refs {
		if ref.Name == "" || names[ref.Name] || ref.GitHubPersonalAccessToken.SecretName == "" {
			return false
		}

		names[ref.Name] = true
	}

	return true
}

func waitingWorkload(
	request workloads.CreateWorkloadRequest, now time.Time,
) (workloads.WorkloadRecord, workloads.Instance, error) {
	var (
		record   workloads.WorkloadRecord
		instance workloads.Instance
	)

	spec, specErr := json.Marshal(request.Spec)
	command, commandErr := json.Marshal(request.Spec.Containers[0].Command)

	envelope, envelopeErr := json.Marshal(struct {
		Name string
		TTL  int64
		Spec string
	}{Name: request.Name, TTL: int64(request.TTL), Spec: string(spec)})
	if specErr != nil || commandErr != nil || envelopeErr != nil {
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
