// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"

	"context"
	"errors"
	"fmt"
	"io"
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

	content, err := s.describe(ctx, workloads.InputContent, data)
	if err != nil {
		return none, err
	}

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

// ReadInput returns the input of a start for the worker that has claimed it,
// once the bytes in the store have the recorded size and digest. An input that's
// gone or damaged is [workloads.ErrContentDamaged], never a shorter answer.
func (s *ContentService) ReadInput(
	ctx context.Context, request workloads.InputRequest,
) (workloads.Input, error) {
	var none workloads.Input

	stored, err := s.claimedInput(ctx, request)
	if err != nil {
		return none, err
	}

	data, err := s.readPart(ctx, stored)
	if err != nil {
		return none, fmt.Errorf("read the input: %w", err)
	}

	return workloads.Input{Data: data, Digest: stored.Digest}, nil
}

// claimedInput returns where the input of a start is, for the worker that has
// claimed it with this reservation in its current run. It returns
// [workloads.ErrNoInput] for a start without one. Before the claim, for every
// other sender, and after a stop or the end, it returns
// [workloads.ErrInputRefused].
func (s *ContentService) claimedInput(
	ctx context.Context, request workloads.InputRequest,
) (workloads.StoredPart, error) {
	var none workloads.StoredPart

	row, err := s.records.ReadInput(ctx, request)
	claim := workloads.Claim{
		StartID: request.StartID, WorkerID: request.WorkerID,
		Run: request.Run, Reservation: request.Reservation,
	}

	switch {
	case err != nil:
		return none, errors.Join(err)
	case domain.Hold(domain.InputMessage, row.Start, row.Worker, claim) != domain.Holds:
		return none, workloads.ErrInputRefused
	case row.Input == nil:
		return none, workloads.ErrNoInput
	}

	return *row.Input, nil
}
