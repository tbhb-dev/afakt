// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"encoding/json/jsontext"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/platform/database"
)

// LogKey identifies one run of one container of a workload instance.
type LogKey struct {
	InstanceID string
	Container  string
	Run        int64
}

// LogStatus is the metadata updated with a log segment or its End.
// Gaps is an array of validated Gap entries. An empty value means no gaps.
type LogStatus struct {
	State       string
	EndReason   string
	LeftRunning bool
	Gaps        jsontext.Value
}

// Log is the durable metadata for a container run. Bytes is the next position.
type Log struct {
	LogStatus

	Keep        string
	Bytes       int64
	StoredBytes int64
}

// LogSegment describes a confirmed object and its half-open position range.
type LogSegment struct {
	First       int64
	Next        int64
	OutputBytes int64
	StoredBytes int64
	ObjectName  string
	Digest      string
}

// ErrLogPosition means a write could not extend an open log at its durable position.
var ErrLogPosition = errors.New("log is absent, ended, or at a different position")

// CreateLog writes the empty, open row for one container run.
func (s *Store) CreateLog(ctx context.Context, key LogKey, keep string) error {
	instance, err := s.db.ID("workload_instance", key.InstanceID)
	if err != nil {
		return err
	}

	return s.exec(ctx, `INSERT INTO workload_logs (instance_id, container, run, keep)
		VALUES ($1, $2, $3, $4)`, instance, key.Container, key.Run, keep)
}

// Log reads one container run. Its End, if present, is at Bytes.
func (s *Store) Log(ctx context.Context, key LogKey) (Log, error) {
	var log Log

	instance, err := s.db.ID("workload_instance", key.InstanceID)
	if err != nil {
		return log, err
	}

	var gaps []byte

	err = s.scan(ctx, []any{
		&log.Keep, &log.Bytes, &log.StoredBytes,
		&log.State, &log.EndReason, &log.LeftRunning, &gaps,
	}, `SELECT keep, bytes, stored_bytes, state, coalesce(end_reason, ''), left_running, gaps
		FROM workload_logs WHERE instance_id=$1 AND container=$2 AND run=$3`,
		instance, key.Container, key.Run)
	log.Gaps = gaps

	return log, err
}

// LogSegments returns the available object references in position order.
func (s *Store) LogSegments(ctx context.Context, key LogKey) ([]LogSegment, error) {
	instance, err := s.db.ID("workload_instance", key.InstanceID)
	if err != nil {
		return nil, err
	}

	var segments []LogSegment

	err = s.each(ctx, func(rows *sql.Rows) error {
		var part LogSegment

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
	ctx context.Context, key LogKey, expected int64, status LogStatus, segment *LogSegment,
) error {
	instance, err := s.db.ID("workload_instance", key.InstanceID)
	if err != nil {
		return err
	}

	first, next, size := expected, expected, int64(0)
	if segment != nil {
		first, next, size = segment.First, segment.Next, segment.StoredBytes
		if first > expected || next <= expected {
			return ErrLogPosition
		}
	} else if status.EndReason == "" {
		return ErrLogPosition
	}

	gaps := string(status.Gaps)
	if gaps == "" {
		gaps = "[]"
	}

	return s.db.InTx(ctx, func(ctx context.Context) error {
		// Updating the log first serializes writers and checks the durable position.
		// If the tail grows, subtract its old object's size from the new total.
		const update = `UPDATE workload_logs
			SET bytes=$5, state=$6, end_reason=$7, left_running=$8, gaps=$9,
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

		err := s.writeOne(ctx, ErrLogPosition, update, instance, key.Container, key.Run,
			expected, next, status.State, database.Optional(status.EndReason), status.LeftRunning,
			gaps, size, first)
		if err != nil || segment == nil {
			return err
		}

		const insert = `INSERT INTO workload_log_segments
			(instance_id, container, run, first_position, next_position, output_bytes, stored_bytes, object_name, digest)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (instance_id, container, run, first_position) DO UPDATE SET
				next_position=excluded.next_position, output_bytes=excluded.output_bytes, stored_bytes=excluded.stored_bytes,
				object_name=excluded.object_name, digest=excluded.digest
			WHERE workload_log_segments.object_name<>excluded.object_name
				AND workload_log_segments.output_bytes<=excluded.output_bytes
			RETURNING container`

		return s.writeOne(ctx, ErrLogPosition, insert, instance, key.Container, key.Run,
			first, next, segment.OutputBytes, size, segment.ObjectName, segment.Digest)
	})
}
