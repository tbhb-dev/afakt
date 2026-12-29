// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package content

import (
	"context"
	"io"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// StoreInput stores an input that a caller uploads with its size and digest, and
// returns a reference to it. If it fails, nothing can refer to the input.
func (s *Service) StoreInput(
	ctx context.Context, size int64, digest string, body io.Reader,
) (workload.ContentRef, error) {
	var none workload.ContentRef

	if size > workload.MaxInputSize {
		return none, workload.ErrContentTooLarge
	}

	// The slot comes before the read, which holds the bytes in memory.
	select {
	case s.writes <- struct{}{}:
		defer func() { <-s.writes }()
	default:
		return none, workload.ErrContentBusy
	}

	data, err := readInput(size, digest, body)
	if err != nil {
		return none, err
	}

	content, err := s.describe(ctx, workload.InputContent, data)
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

	return workload.ContentRef{ID: content.ID, Size: content.Size, Digest: content.Digest}, nil
}

// readInput reads the whole body, and checks it against what the caller said.
func readInput(size int64, digest string, body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, workload.MaxInputSize+1))

	switch {
	case len(data) > workload.MaxInputSize:
		return nil, workload.ErrContentTooLarge
	case err != nil || int64(len(data)) != size:
		return nil, workload.ErrContentSize
	case workload.Digest(data) != digest:
		return nil, workload.ErrContentDigest
	}

	return data, nil
}
