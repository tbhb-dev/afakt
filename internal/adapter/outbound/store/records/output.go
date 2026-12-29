// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// AdmitOutput checks a part and, in the same transaction, records the content that
// it's about to be written to. It returns true with the answer if there's nothing
// to write: the part is stored already, or the server takes no more of the stream.
// A part beyond a limit marks its stream as missing.
func (s Store) AdmitOutput(
	ctx context.Context, part workload.OutputPart, content workload.Content,
) (workload.OutputAnswer, bool, error) {
	var (
		answer workload.OutputAnswer
		done   bool
	)

	keys, err := s.partKeys(part)
	if err != nil {
		return answer, false, err
	}

	err = s.transaction(ctx, func(transaction *sql.Tx) error {
		place, err := s.placePart(ctx, transaction, keys, part)
		if err != nil || place.done {
			answer, done = place.answer, place.done

			return err
		}

		_, err = transaction.ExecContext(ctx, `INSERT INTO workload_outputs
			(start_id, stream, complete_size, is_missing) VALUES ($1, $2, 0, false)
			ON CONFLICT (start_id, stream) DO NOTHING`, keys.start, string(part.Stream))
		if err != nil {
			return fmt.Errorf("record output stream: %w", err)
		}

		fits, err := s.fitsLimits(ctx, transaction, keys, part, content.CreatedAt, place.position)
		if err != nil {
			return err
		}

		if !fits {
			answer, done = workload.OutputAnswer{NextOffset: place.position, Stop: true}, true

			return markMissing(ctx, transaction, keys.start, part.Stream)
		}

		return s.insertContent(ctx, transaction, content)
	})

	return answer, done, err
}

// CommitOutput makes a part's content available, appends the part and moves the
// stream's end, all in one transaction.
func (s Store) CommitOutput(
	ctx context.Context, part workload.OutputPart, contentID, nuid string, now time.Time,
) (workload.OutputAnswer, error) {
	var answer workload.OutputAnswer

	keys, keyErr := s.partKeys(part)
	content, contentErr := s.databaseID("workload_content", contentID)

	err := errors.Join(keyErr, contentErr)
	if err != nil {
		return answer, err
	}

	err = s.transaction(ctx, func(transaction *sql.Tx) error {
		place, err := s.placePart(ctx, transaction, keys, part)
		if err != nil {
			return err
		}

		answer = place.answer
		// Another request stored the part meanwhile, or the stream ended.
		if place.done {
			return s.discard(ctx, transaction, discardOne, now, content)
		}

		const complete = `UPDATE workload_content SET state='available', object_nuid=$1,
			available_at=$2 WHERE id=$3 AND state='writing' AND write_until>$2 RETURNING id`

		err = writeOne(transaction.QueryRowContext(ctx, complete, nuid, s.timeValue(now), content),
			workload.ErrContentNotAvailable)
		if err != nil {
			return err
		}

		answer = workload.OutputAnswer{NextOffset: part.Offset + part.Size, Stop: false}

		err = appendPart(ctx, transaction, keys.start, content, part)
		if err != nil {
			return err
		}

		// Whatever else was being written to this stream was for the same offset,
		// so it can't be stored anymore, and doesn't count against a limit.
		return s.discard(ctx, transaction, discardStream, now,
			keys.start, string(part.Stream))
	})

	return answer, err
}

func appendPart(
	ctx context.Context, transaction *sql.Tx, start, content string, part workload.OutputPart,
) error {
	_, err := transaction.ExecContext(ctx, `INSERT INTO workload_output_parts
		(start_id, stream, part_offset, size, digest, content_id) VALUES ($1, $2, $3, $4, $5, $6)`,
		start, string(part.Stream), part.Offset, part.Size, part.Digest, content)
	if err != nil {
		return fmt.Errorf("record output part: %w", err)
	}

	_, err = transaction.ExecContext(ctx, `UPDATE workload_outputs SET complete_size=$1
		WHERE start_id=$2 AND stream=$3`, part.Offset+part.Size, start, string(part.Stream))
	if err != nil {
		return fmt.Errorf("move the end of the output: %w", err)
	}

	return nil
}

// Both mark content that's still writing for the sweep to delete: one piece, or
// all of one stream.
const (
	discardOne = `UPDATE workload_content SET state='deleting', deleting_at=$1
		WHERE state='writing' AND id=$2`
	discardStream = `UPDATE workload_content SET state='deleting', deleting_at=$1
		WHERE state='writing' AND start_id=$2 AND stream=$3`
)

func (s Store) discard(
	ctx context.Context, transaction *sql.Tx, query string, now time.Time, args ...any,
) error {
	_, err := transaction.ExecContext(ctx, query, append([]any{s.timeValue(now)}, args...)...)
	if err != nil {
		return fmt.Errorf("discard content: %w", err)
	}

	return nil
}

type partKeys struct{ start, worker string }

func (s Store) partKeys(part workload.OutputPart) (partKeys, error) {
	start, startErr := s.databaseID("workload_start", part.StartID)
	worker, workerErr := s.databaseID("worker", part.WorkerID)

	return partKeys{start, worker}, errors.Join(startErr, workerErr)
}

// placement is where a part goes, or the answer to one that goes nowhere.
type placement struct {
	answer   workload.OutputAnswer
	done     bool
	position int64
}

// placePart checks, with the start's row locked, that the sender holds the claim
// and that the part follows directly on the last one, or is stored already.
func (s Store) placePart(
	ctx context.Context, transaction *sql.Tx, keys partKeys, part workload.OutputPart,
) (placement, error) {
	var place placement

	open, err := s.checkClaim(ctx, transaction, keys, part)
	if err != nil {
		return place, err
	}

	var (
		size   int64
		digest string
	)

	err = transaction.QueryRowContext(ctx, `SELECT size, digest FROM workload_output_parts
		WHERE start_id=$1 AND stream=$2 AND part_offset=$3`,
		keys.start, string(part.Stream), part.Offset).Scan(&size, &digest)

	switch {
	case err == nil && size == part.Size && digest == part.Digest:
		place.answer, place.done = workload.OutputAnswer{
			NextOffset: part.Offset + size,
			Stop:       false,
		}, true

		return place, nil
	case err == nil:
		return place, workload.ErrOutputConflict
	case !errors.Is(err, sql.ErrNoRows):
		return place, fmt.Errorf("read output part: %w", err)
	case !open:
		// An ended start takes nothing but a repetition.
		return place, workload.ErrOutputRefused
	}

	return followStream(ctx, transaction, keys, part)
}

// followStream places a part that isn't stored yet at the end of its stream.
func followStream(
	ctx context.Context, transaction *sql.Tx, keys partKeys, part workload.OutputPart,
) (placement, error) {
	var (
		place   placement
		stopped bool
	)

	err := transaction.QueryRowContext(ctx, `SELECT complete_size, is_missing OR sealed_at IS NOT NULL
		FROM workload_outputs WHERE start_id=$1 AND stream=$2`,
		keys.start, string(part.Stream)).
		Scan(&place.position, &stopped)

	switch {
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return place, fmt.Errorf("read output stream: %w", err)
	case stopped:
		place.answer, place.done = workload.OutputAnswer{
			NextOffset: place.position,
			Stop:       true,
		}, true
	case part.Offset != place.position:
		return place, workload.ErrOutputConflict
	}

	return place, nil
}

// checkClaim locks the start, and refuses anyone but the worker that claimed it,
// with this reservation and the run of its latest report. It says whether the
// start is still claimed.
func (s Store) checkClaim(
	ctx context.Context, transaction *sql.Tx, keys partKeys, part workload.OutputPart,
) (bool, error) {
	var (
		state       workload.StartState
		worker      sql.NullString
		reservation sql.NullInt64
		claimed     storedTime
	)

	err := transaction.QueryRowContext(ctx, `SELECT state, worker_id, reservation_no, claimed_at
		FROM workload_starts WHERE id=$1`+s.forUpdate(), keys.start).
		Scan(&state, &worker, &reservation, &claimed)
	if errors.Is(err, sql.ErrNoRows) {
		return false, workload.ErrNotFound
	}

	if err != nil {
		return false, fmt.Errorf("read workload start: %w", err)
	}

	// The database allows only positive reservation numbers.
	if claimed.IsZero() || worker.String != keys.worker ||
		uint64(max(reservation.Int64, 0)) != part.Reservation {
		return false, workload.ErrOutputRefused
	}

	var run int64

	err = transaction.QueryRowContext(ctx,
		"SELECT report_run FROM workers WHERE id=$1 AND removed_at IS NULL", keys.worker).Scan(&run)
	if errors.Is(err, sql.ErrNoRows) || err == nil && uint64(max(run, 0)) != part.Run {
		return false, workload.ErrOutputRefused
	}

	if err != nil {
		return false, fmt.Errorf("read worker: %w", err)
	}

	return state == workload.StartClaimed, nil
}

// fitsLimits says whether the part fits its stream and its start. What's being
// written to the other stream counts too. Writes to this one are for the same
// offset as the part, so only one of them can count.
func (s Store) fitsLimits(
	ctx context.Context, transaction *sql.Tx, keys partKeys, part workload.OutputPart,
	now time.Time, position int64,
) (bool, error) {
	const totals = `SELECT
		(SELECT count(*) FROM workload_output_parts WHERE start_id=$1 AND stream=$2),
		(SELECT CAST(coalesce(sum(size), 0) AS bigint) FROM workload_output_parts WHERE start_id=$1),
		(SELECT coalesce(max(size), 0) FROM workload_content
			WHERE start_id=$1 AND stream<>$2 AND state='writing' AND write_until>$3)`

	var parts, stored, writing int64

	err := transaction.QueryRowContext(ctx, totals, keys.start, string(part.Stream),
		s.timeValue(now)).Scan(&parts, &stored, &writing)
	if err != nil {
		return false, fmt.Errorf("add up the output: %w", err)
	}

	return part.Size <= workload.MaxOutputPartSize &&
		parts < workload.MaxOutputStreamParts &&
		position+part.Size <= workload.MaxOutputStreamSize &&
		stored+writing+part.Size <= workload.MaxOutputStartSize, nil
}

// markMissing records that a stream of a start misses something for good.
func markMissing(
	ctx context.Context, transaction *sql.Tx, start string, stream workload.Stream,
) error {
	_, err := transaction.ExecContext(ctx, `UPDATE workload_outputs SET is_missing=true
		WHERE start_id=$1 AND stream=$2`, start, string(stream))
	if err == nil {
		_, err = transaction.ExecContext(ctx,
			"UPDATE workload_starts SET is_output_missing=true WHERE id=$1", start)
	}

	if err != nil {
		return fmt.Errorf("mark output as missing: %w", err)
	}

	return nil
}

// OutputParts returns a stream of a start in the project, with the parts that
// have bytes of the query's range, in order. One statement reads them, so they
// never mix two moments.
func (s Store) OutputParts(
	ctx context.Context, query workload.OutputQuery,
) (workload.Output, []workload.StoredPart, error) {
	const read = `SELECT o.complete_size, o.expected_size, o.is_missing, o.sealed_at,
		p.part_offset, p.size, p.digest, c.object_name, c.object_nuid
		FROM workload_starts s
		LEFT JOIN workload_outputs o ON o.start_id=s.id AND o.stream=$4
		LEFT JOIN workload_output_parts p ON p.start_id=s.id AND p.stream=$4
			AND p.part_offset<$5 AND p.part_offset+p.size>$6
		LEFT JOIN workload_content c ON c.id=p.content_id
		WHERE s.project_id=$1 AND s.workload_id=$2 AND s.id=$3
		ORDER BY p.part_offset`

	var output workload.Output

	project, projectErr := s.databaseID("project", query.ProjectID)
	parent, parentErr := s.databaseID("workload", query.WorkloadID)
	start, startErr := s.databaseID("workload_start", query.StartID)

	err := errors.Join(projectErr, parentErr, startErr)
	if err != nil {
		return output, nil, err
	}

	rows, err := s.db.QueryContext(ctx, read, project, parent, start, string(query.Stream),
		query.Offset+query.Size, query.Offset)
	if err != nil {
		return output, nil, fmt.Errorf("read output: %w", err)
	}

	defer func() { _ = rows.Close() }()

	return scanOutput(rows)
}

// scanOutput reads the rows of OutputParts: the stream, each with one part or none.
func scanOutput(rows *sql.Rows) (workload.Output, []workload.StoredPart, error) {
	var (
		output workload.Output
		parts  []workload.StoredPart
		found  bool
	)

	for rows.Next() {
		var (
			stream             streamStatus
			offset, size       sql.NullInt64
			digest, name, nuid sql.NullString
		)

		err := rows.Scan(append(stream.targets(), &offset, &size, &digest, &name, &nuid)...)
		if err != nil {
			return output, nil, fmt.Errorf("read output: %w", err)
		}

		output, found = stream.output(), true

		if offset.Valid {
			parts = append(parts, workload.StoredPart{
				Offset: offset.Int64, Size: size.Int64, Digest: digest.String,
				ObjectName: name.String, ObjectNUID: nuid.String,
			})
		}
	}

	err := rows.Err()
	if err == nil && !found {
		err = workload.ErrNotFound
	}

	return output, parts, errors.Join(err)
}
