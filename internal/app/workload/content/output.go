// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package content

import (
	"context"
	"errors"
	"fmt"
	"io"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// StoreOutput stores one part of an output stream. The answer says where the
// stream goes on, or that the worker has to stop sending it.
func (s *Service) StoreOutput(
	ctx context.Context, part workload.OutputPart, body io.Reader,
) (workload.OutputAnswer, error) {
	var none workload.OutputAnswer

	data, err := io.ReadAll(io.LimitReader(body, workload.MaxOutputPartSize+1))

	switch {
	case err != nil || len(data) == 0:
		return none, workload.ErrContentSize
	// A part beyond the limit has only been read up to there.
	case len(data) <= workload.MaxOutputPartSize && workload.Digest(data) != part.Digest:
		return none, workload.ErrContentDigest
	}

	part.Size = int64(len(data))

	content, err := s.describe(ctx, workload.OutputContent, data)
	if err != nil {
		return none, err
	}

	content.StartID, content.Stream = part.StartID, part.Stream

	answer, done, err := s.records.AdmitOutput(ctx, part, content)
	if err != nil || done {
		return answer, err
	}

	nuid, err := s.write(ctx, content, data)
	if err == nil {
		answer, err = s.records.CommitOutput(ctx, part, content.ID, nuid, s.now())
	}

	if err != nil {
		return none, s.release(ctx, content, err)
	}

	return answer, nil
}

// ReadOutput returns the bytes of a stream from the query's offset, at most as
// many as it asks for. It checks the size and digest of every part that it takes
// bytes from. A part that's damaged or gone is an error, never a shorter answer.
func (s *Service) ReadOutput(
	ctx context.Context, query workload.OutputQuery,
) (workload.OutputSlice, error) {
	var none workload.OutputSlice

	output, parts, err := s.records.OutputParts(ctx, query)
	if err != nil {
		return none, err
	}

	if query.Offset > output.Size {
		return none, workload.ErrOutputOffset
	}

	end := min(query.Offset+query.Size, output.Size)
	data := make([]byte, 0, end-query.Offset)
	next := query.Offset

	for _, part := range parts {
		// Each part has to go on where the bytes so far end.
		if next >= end || part.Offset > next {
			break
		}

		stored, err := s.readPart(ctx, part)
		if err != nil {
			return none, fmt.Errorf("read the part at %d: %w", part.Offset, err)
		}

		upTo := min(end, part.Offset+part.Size)
		data = append(data, stored[next-part.Offset:upTo-part.Offset]...)
		next = upTo
	}

	if next != end {
		return none, fmt.Errorf("no part at %d: %w", next, workload.ErrContentDamaged)
	}

	return workload.OutputSlice{Data: data, End: end, State: output.State()}, nil
}

// readPart returns a part's bytes once they have its size and digest.
func (s *Service) readPart(ctx context.Context, part workload.StoredPart) ([]byte, error) {
	data, err := s.objects.Get(ctx, part.ObjectName, part.ObjectNUID, part.Size)
	if err != nil {
		return nil, errors.Join(err)
	}

	if int64(len(data)) != part.Size || workload.Digest(data) != part.Digest {
		return nil, workload.ErrContentDamaged
	}

	return data, nil
}
