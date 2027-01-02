// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/database"
)

// CreateLog writes the empty, open row for one container run.
func (s *Store) CreateLog(ctx context.Context, key domain.LogKey, keep string) error {
	instance, err := s.db.ID("workload_instance", key.InstanceID)
	if err != nil {
		return err
	}

	return s.exec(ctx, `INSERT INTO workload_logs (instance_id, container, run, keep)
		VALUES ($1, $2, $3, $4)`, instance, key.Container, key.Run, keep)
}

// Log reads one container run. Its End, if present, is at Bytes.
func (s *Store) Log(ctx context.Context, key domain.LogKey) (domain.Log, error) {
	var log domain.Log

	instance, err := s.db.ID("workload_instance", key.InstanceID)
	if err != nil {
		return log, err
	}

	var gaps []byte

	err = s.scan(ctx, []any{
		&log.Keep, &log.Bytes, &log.StoredBytes,
		&log.State, &log.EndReason, &log.LeftRunning, &gaps,
	}, `SELECT keep, bytes, stored_bytes, state, coalesce(end_reason, ''), is_left_running, gaps
		FROM workload_logs WHERE instance_id=$1 AND container=$2 AND run=$3`,
		instance, key.Container, key.Run)
	log.Gaps = gaps

	return log, err
}

// LogSegments returns the available object references in position order.
func (s *Store) LogSegments(ctx context.Context, key domain.LogKey) ([]domain.LogSegment, error) {
	instance, err := s.db.ID("workload_instance", key.InstanceID)
	if err != nil {
		return nil, err
	}

	var segments []domain.LogSegment

	err = s.each(ctx, func(rows *sql.Rows) error {
		var part domain.LogSegment

		err := rows.Scan(
			&part.First, &part.Next, &part.OutputBytes, &part.StoredBytes,
			&part.ObjectName, &part.Digest,
		)
		if err != nil {
			return fmt.Errorf("read a log segment: %w", err)
		}

		segments = append(segments, part)

		return nil
	}, `SELECT first_position, next_position, output_bytes, stored_bytes, object_name, digest
		FROM workload_log_segments WHERE instance_id=$1 AND container=$2 AND run=$3 AND NOT is_deleting
		ORDER BY first_position`, instance, key.Container, key.Run)

	return segments, err
}

// SaveLog commits the status and a confirmed segment together. A segment can
// begin at expected or extend the current tail under a new object name. With
// no segment, the call records an End at expected.
func (s *Store) SaveLog(
	ctx context.Context,
	key domain.LogKey,
	expected int64,
	status domain.LogStatus,
	segment *domain.LogSegment,
) error {
	instance, err := s.db.ID("workload_instance", key.InstanceID)
	if err != nil {
		return err
	}

	first, next, size := expected, expected, int64(0)
	if segment != nil {
		first, next, size = segment.First, segment.Next, segment.StoredBytes
		if first > expected || next <= expected {
			return domain.ErrLogPosition
		}
	} else if status.EndReason == "" {
		return domain.ErrLogPosition
	}

	gaps := cmp.Or(string(status.Gaps), "[]")

	return s.db.InTx(ctx, func(ctx context.Context) error {
		// Updating the log first serializes writers and checks the durable position.
		// If the tail grows, subtract its old object's size from the new total.
		update := `UPDATE workload_logs
			SET bytes=$5, state=$6, end_reason=$7, is_left_running=$8, gaps=$9, updated_at=` + s.db.Now() + `,
				stored_bytes=stored_bytes + ($10 - coalesce((
					SELECT stored_bytes FROM workload_log_segments
					WHERE instance_id=$1 AND container=$2 AND run=$3 AND first_position=$11
				), 0))
			WHERE instance_id=$1 AND container=$2 AND run=$3 AND bytes=$4 AND state='Open'
				AND ($11=$4 OR EXISTS (
					SELECT 1 FROM workload_log_segments
					WHERE instance_id=$1 AND container=$2 AND run=$3 AND first_position=$11
						AND next_position=$4 AND stored_bytes<$10 AND NOT is_deleting
				))
			RETURNING container`

		err := s.writeOne(ctx, domain.ErrLogPosition, update, instance, key.Container, key.Run,
			expected, next, status.State, database.Optional(status.EndReason), status.LeftRunning,
			gaps, size, first)
		if err != nil || segment == nil {
			return err
		}

		insert := `INSERT INTO workload_log_segments
			(instance_id, container, run, first_position, next_position, output_bytes, stored_bytes, object_name, digest)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (instance_id, container, run, first_position) DO UPDATE SET
				next_position=excluded.next_position, output_bytes=excluded.output_bytes, stored_bytes=excluded.stored_bytes,
				object_name=excluded.object_name, digest=excluded.digest, updated_at=` + s.db.Now() + `
			WHERE workload_log_segments.object_name<>excluded.object_name
				AND workload_log_segments.output_bytes<=excluded.output_bytes
			RETURNING container`

		return s.writeOne(ctx, domain.ErrLogPosition, insert, instance, key.Container, key.Run,
			first, next, segment.OutputBytes, size, segment.ObjectName, segment.Digest)
	})
}
