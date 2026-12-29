// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package content

import (
	"context"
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
