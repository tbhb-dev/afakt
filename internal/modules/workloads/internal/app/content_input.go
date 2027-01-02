// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// StoreInput stores an input that a caller uploads with its size and digest, and
// returns a reference to it. If it fails, nothing can refer to the input.
func (s *ContentService) StoreInput(
	ctx context.Context, size int64, digest string, body io.Reader,
) (workloads.ContentRef, error) {
	var none workloads.ContentRef

	if size > domain.MaxInputSize {
		return none, workloads.ErrContentTooLarge
	}

	// The slot comes before the read, which holds the bytes in memory.
	select {
	case s.writes <- struct{}{}:
		defer func() { <-s.writes }()
	default:
		return none, workloads.ErrContentBusy
	}

	data, err := readInput(size, digest, body)
	if err != nil {
		return none, err
	}

	content, err := s.describe(ctx, data)
	if err != nil {
		return none, err
	}

	content.Kind = workloads.InputContent

	err = s.records.BeginContent(ctx, content)
	if err != nil {
		return none, err
	}

	nuid, err := s.write(ctx, content, data)
	if err == nil {
		err = s.records.CompleteContent(ctx, content.ID, nuid, s.now())
	}

	if err != nil {
		return none, s.release(ctx, content, err)
	}

	return workloads.ContentRef{ID: content.ID, Size: content.Size, Digest: content.Digest}, nil
}

// readInput reads the whole body, and checks it against what the caller said.
func readInput(size int64, digest string, body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, domain.MaxInputSize+1))

	switch {
	case len(data) > domain.MaxInputSize:
		return nil, workloads.ErrContentTooLarge
	case err != nil || int64(len(data)) != size:
		return nil, workloads.ErrContentSize
	case domain.Digest(data) != digest:
		return nil, workloads.ErrContentDigest
	}

	return data, nil
}

// ReadInput returns the input of an instance for the worker that holds its claim,
// once the bytes in the store have the recorded size and digest. An input that's
// gone or damaged is [workloads.ErrContentDamaged], never a shorter answer.
func (s *ContentService) ReadInput(ctx context.Context, claim workloads.Claim) ([]byte, error) {
	ref, err := s.claimedInput(ctx, claim)
	if err != nil {
		return nil, err
	}

	select {
	case s.transfers <- struct{}{}:
		defer func() { <-s.transfers }()
	case <-ctx.Done():
		return nil, errors.Join(context.Cause(ctx))
	}

	stored, err := s.records.StoredInput(ctx, ref.ID)
	if err != nil {
		return nil, err
	}

	data, err := s.objects.Get(ctx, stored.ObjectName, stored.ObjectNUID, stored.Size)
	if err != nil {
		return nil, fmt.Errorf("read the input: %w", err)
	}

	if int64(len(data)) != ref.Size || domain.Digest(data) != ref.Digest {
		return nil, workloads.ErrContentDamaged
	}

	return data, nil
}

// claimedInput returns the reference to the input of an instance whose claim the
// sender holds.
func (s *ContentService) claimedInput(
	ctx context.Context, claim workloads.Claim,
) (*workloads.ContentRef, error) {
	row, err := s.records.ReadHeld(ctx, claim)
	if err == nil && row.Instance.WorkerID != claim.WorkerID {
		err = workloads.ErrWorkloadNotFound
	}

	if err != nil {
		return nil, err
	}

	if domain.Hold(domain.InputMessage, row.Instance, row.Worker, claim) != domain.Holds {
		return nil, workloads.ErrClaimRefused
	}

	var spec workloads.JobSpec

	// A decoder's error can quote the spec.
	if json.Unmarshal([]byte(row.Spec), &spec) != nil {
		return nil, errClaimSpec
	}

	ref := mainContainer(spec).StdinContent
	if ref == nil {
		return nil, workloads.ErrNoInput
	}

	return ref, nil
}
