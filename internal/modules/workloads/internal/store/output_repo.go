// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// OutputPart returns the stored part of a stream at the part's offset, or nil.
func (s *Store) OutputPart(
	ctx context.Context, part workloads.OutputPart,
) (*workloads.StoredPart, error) {
	var none *workloads.StoredPart

	start, err := s.db.ID("workload_start", part.StartID)
	if err != nil {
		return none, err
	}

	stored := workloads.StoredPart{
		Offset: part.Offset, Size: 0, Digest: "", ObjectName: "", ObjectNUID: "",
	}

	err = s.scan(ctx, []any{&stored.Size, &stored.Digest},
		`SELECT size, digest FROM workload_output_parts
		WHERE start_id=$1 AND stream=$2 AND part_offset=$3`,
		start, string(part.Stream), part.Offset)
	if errors.Is(err, sql.ErrNoRows) {
		return none, nil // The port answers nil without a part.
	}

	if err != nil {
		return none, fmt.Errorf("read output part: %w", err)
	}

	return &stored, nil
}

// OutputUsage counts what the part's start takes. Only writes that still have
// time at now count.
func (s *Store) OutputUsage(
	ctx context.Context, part workloads.OutputPart, now time.Time,
) (domain.OutputUsage, error) {
	var usage domain.OutputUsage

	start, err := s.db.ID("workload_start", part.StartID)
	if err != nil {
		return usage, err
	}

	const totals = `SELECT
		(SELECT count(*) FROM workload_output_parts WHERE start_id=$1 AND stream=$2),
		(SELECT CAST(coalesce(sum(size), 0) AS bigint) FROM workload_output_parts WHERE start_id=$1),
		(SELECT coalesce(max(size), 0) FROM workload_content
			WHERE start_id=$1 AND stream<>$2 AND state='writing' AND write_until>$3)`

	err = s.scan(ctx, []any{&usage.Parts, &usage.Stored, &usage.Writing}, totals,
		start, string(part.Stream), s.db.TimeValue(now))
	if err != nil {
		return usage, fmt.Errorf("add up the output: %w", err)
	}

	return usage, nil
}

// MarkOutputMissing records that a stream of a locked start misses something for
// good.
func (s *Store) MarkOutputMissing(
	ctx context.Context, startID string, stream workloads.Stream,
) error {
	start, err := s.db.ID("workload_start", startID)
	if err != nil {
		return err
	}

	err = s.exec(ctx, `INSERT INTO workload_outputs (start_id, stream, complete_size, is_missing)
		VALUES ($1, $2, 0, true)
		ON CONFLICT (start_id, stream) DO UPDATE SET is_missing=true`, start, string(stream))
	if err == nil {
		err = s.exec(ctx, "UPDATE workload_starts SET is_output_missing=true WHERE id=$1", start)
	}

	if err != nil {
		return fmt.Errorf("mark output as missing: %w", err)
	}

	return nil
}

// AppendPart records a stored part with its content, and moves the end of its
// stream behind it.
func (s *Store) AppendPart(
	ctx context.Context, part workloads.OutputPart, contentID string,
) error {
	start, startErr := s.db.ID("workload_start", part.StartID)
	content, contentErr := s.db.ID("workload_content", contentID)

	err := errors.Join(startErr, contentErr)
	if err != nil {
		return err
	}

	// The stream's row comes first, because the part refers to it.
	err = s.exec(ctx, `INSERT INTO workload_outputs (start_id, stream, complete_size, is_missing)
		VALUES ($1, $2, $3, false)
		ON CONFLICT (start_id, stream) DO UPDATE SET complete_size=excluded.complete_size`,
		start, string(part.Stream), part.Offset+part.Size)
	if err != nil {
		return fmt.Errorf("move the end of the output: %w", err)
	}

	err = s.exec(ctx, `INSERT INTO workload_output_parts
		(start_id, stream, part_offset, size, digest, content_id) VALUES ($1, $2, $3, $4, $5, $6)`,
		start, string(part.Stream), part.Offset, part.Size, part.Digest, content)
	if err != nil {
		return fmt.Errorf("record output part: %w", err)
	}

	return nil
}

// DiscardStreamContent marks everything that's still being written to a stream of
// a start for the sweep to delete.
func (s *Store) DiscardStreamContent(
	ctx context.Context, startID string, stream workloads.Stream, now time.Time,
) error {
	start, err := s.db.ID("workload_start", startID)
	if err != nil {
		return err
	}

	err = s.exec(ctx, `UPDATE workload_content SET state='deleting', deleting_at=$1
		WHERE state='writing' AND start_id=$2 AND stream=$3`,
		s.db.TimeValue(now), start, string(stream))
	if err != nil {
		return fmt.Errorf("discard content: %w", err)
	}

	return nil
}
