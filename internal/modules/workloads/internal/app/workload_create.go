// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// resolveLimit is how long the server waits for a registry to name the digest of
// a tag, its tries included.
const resolveLimit = 20 * time.Second

var errRegistryAnswer = errors.New("the registry named no sha256 digest")

// ImageDigests names the digest that the image a caller wrote stands for now,
// without a sign-in, and pulls nothing. It fails with
// [workloads.ErrImageReference], [workloads.ErrImageNotFound] or
// [workloads.ErrImageRefused] when one of those is why.
type ImageDigests interface {
	Digest(ctx context.Context, written string) (string, error)
}

// CreateWorkload records the workload and its first instance, then offers waiting
// work to an available worker. The IDs are present after creation commits, even
// if the scheduling attempt fails. A retry with the same key recovers the IDs,
// also after the image's tag has moved.
func (s *ReportService) CreateWorkload(
	ctx context.Context, request workloads.CreateWorkloadRequest,
) (workloads.CreatedWorkload, error) {
	var none workloads.CreatedWorkload

	request.Spec = withDefaults(request.Spec)

	err := checkCreate(request)
	if err != nil {
		return none, err
	}

	record, instance, err := waitingWorkload(request, time.Now().UTC())
	if err != nil {
		return none, err
	}

	created, err := s.record(ctx, record, instance, request.Spec.Containers[0].Image)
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

// record writes a new workload with the digest of its image. A request that was
// recorded before asks no registry, so that it gets the same workload back.
func (s *ReportService) record(
	ctx context.Context, record workloads.WorkloadRecord, instance workloads.Instance,
	image string,
) (workloads.CreatedWorkload, error) {
	created, found, err := s.store.CreatedBefore(ctx, instance)
	if err != nil || found {
		return created, err
	}

	digest, err := s.imageDigest(ctx, image)
	if err != nil {
		return workloads.CreatedWorkload{}, err
	}

	return s.store.CreateWorkload(ctx, record, instance, digest)
}

// withDefaults writes the fixed defaults into a copy of spec, once, so that a
// later afakt with other ones doesn't change the workload.
func withDefaults(spec workloads.JobSpec) workloads.JobSpec {
	spec.Containers = slices.Clone(spec.Containers)

	for i := range spec.Containers {
		if spec.Containers[i].Image == "" {
			spec.Containers[i].Image = workloads.DefaultImage
		}
	}

	return spec
}

func checkCreate(request workloads.CreateWorkloadRequest) error {
	if request.Spec.Type != "job" || len(request.Spec.Containers) != 1 ||
		request.TTL <= 0 || request.RequestKey == "" ||
		request.Spec.Resources.VCPUs < 1 || request.Spec.Resources.Memory == "" ||
		!validCredentialReferences(request.Spec.Credentials) {
		return workloads.ErrInvalidWorkload
	}

	// The server checks each target again, whatever the caller has checked.
	for _, target := range request.Spec.AllowPrivate {
		_, err := domain.ParsePrivateTarget(target)
		if err != nil {
			return errors.Join(err)
		}
	}

	return nil
}

// imageDigest asks which digest the image that a caller wrote stands for now.
func (s *ReportService) imageDigest(ctx context.Context, written string) (string, error) {
	waiting, cancel := context.WithTimeout(ctx, resolveLimit)
	defer cancel()

	digest, err := s.digests.Digest(waiting, written)
	// Whatever a registry answers has to be a sha256 digest before it's recorded.
	if err == nil {
		if _, ok := workloads.ImageDigest("image@" + digest); ok {
			return digest, nil
		}

		err = errRegistryAnswer
	}

	if ctx.Err() != nil {
		return "", fmt.Errorf("resolve the image: %w", ctx.Err())
	}

	// A reference that can't be read may hold a password, so nothing repeats it.
	if errors.Is(err, workloads.ErrImageReference) {
		return "", errors.Join(err)
	}

	reason := "the registry can't be asked, so try again once it answers"

	switch {
	case errors.Is(err, workloads.ErrImageNotFound):
		reason = "the registry doesn't have it"
	case errors.Is(err, workloads.ErrImageRefused):
		reason = "the registry doesn't show it without a sign-in, " +
			"so it's private or doesn't exist"
	}

	return "", &workloads.ImageUnresolvedError{Image: written, Reason: reason, Cause: err}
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
