// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"encoding/json/v2"
	"errors"
	"strconv"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// CreateWorkload records the workload and its first start, then offers waiting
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

	if err := s.checkPlaceholderProviders(
		ctx,
		request.ProjectID,
		request.Spec.Credentials,
	); err != nil {
		return none, err
	}

	record, start, err := waitingWorkload(request, time.Now().UTC())
	if err != nil {
		return none, err
	}

	created, err := s.store.CreateWorkload(ctx, record, start, imageDigest)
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

	if err := checkCredentialReferences(request.Spec.Credentials); err != nil {
		return "", err
	}

	return digest, nil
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
			err := checkPlaceholder(field+".placeholder", *ref.Placeholder, envNames)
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
	for i, ref := range refs {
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
				Field:  "credentials[" + strconv.Itoa(i) + "].placeholder.generate",
				Reason: "the named secret cannot supply a generated placeholder",
			}
		}

		if err != nil {
			return err
		}
	}

	return nil
}

func checkPlaceholder(
	field string,
	placeholder workloads.CredentialPlaceholder,
	seen map[string]bool,
) error {
	if !placeholder.Generate {
		return &workloads.CredentialFieldError{Field: field + ".generate", Reason: "must be true"}
	}

	if len(placeholder.EnvNames) == 0 ||
		len(placeholder.EnvNames) > workloads.MaxPlaceholderEnvNames {
		return &workloads.CredentialFieldError{
			Field:  field + ".envNames",
			Reason: "must contain one to four names",
		}
	}

	for i, name := range placeholder.EnvNames {
		if !workloads.ValidPlaceholderEnvName(name) || seen[name] {
			return &workloads.CredentialFieldError{
				Field:  field + ".envNames[" + strconv.Itoa(i) + "]",
				Reason: "must be a valid, unique name that afakt does not use",
			}
		}

		seen[name] = true
	}

	return nil
}

func waitingWorkload(
	request workloads.CreateWorkloadRequest, now time.Time,
) (workloads.WorkloadRecord, workloads.Start, error) {
	var (
		record workloads.WorkloadRecord
		start  workloads.Start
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
		return record, start, workloads.ErrInvalidWorkload
	}

	record.ID = typeid.New("workload", now, idbytes.New())
	record.ProjectID, record.Name, record.TTL = request.ProjectID, request.Name, request.TTL
	record.Spec, record.CreatedAt, record.State, record.Revision = workloads.StoredSpec(
		spec,
	), now, workloads.WorkloadWaiting, 1

	start.ID = typeid.New("workload_start", now, idbytes.New())
	start.WorkloadID, start.ProjectID = record.ID, record.ProjectID
	start.RequestNamespace, start.RequestKey = workloads.APIRequests, request.RequestKey
	start.RequestDigest = strings.TrimPrefix(domain.Digest(envelope), "sha256:")
	start.CreatedAt, start.Age, start.Command = now, now, string(command)
	start.State, start.Revision = workloads.StartWaiting, 1

	return record, start, nil
}
