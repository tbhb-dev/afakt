// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// errMoved means that a start got or lost its worker before its locks were held.
var errMoved = errors.New("the start's worker changed")

type stopKeys struct{ project, workload, start string }

// StopStart marks a start of a workload so that it stops, within grace. The mark
// stays, and a second stop changes nothing. A start without a claim ends at once.
// A claimed one keeps its room until its worker confirms the end, and the notice
// has the control number that the worker learns the stop with.
func (s Store) StopStart(
	ctx context.Context, projectID, workloadID, startID string, grace time.Duration,
) (worker.Notice, error) {
	var notice worker.Notice

	project, projectErr := s.database.ID("project", projectID)
	parent, parentErr := s.database.ID("workload", workloadID)
	start, startErr := s.database.ID("workload_start", startID)

	err := errors.Join(projectErr, parentErr, startErr)
	if err != nil {
		return notice, err
	}

	keys := stopKeys{project, parent, start}

	// The worker's lock comes first, and only the start says which one that is.
	for {
		err = s.database.Transaction(ctx, func(transaction *sql.Tx) error {
			var err error

			notice, err = s.stop(ctx, transaction, keys, grace)

			return err
		})
		if !errors.Is(err, errMoved) || ctx.Err() != nil {
			return notice, err
		}
	}
}

func (s Store) stop(
	ctx context.Context, transaction *sql.Tx, keys stopKeys, grace time.Duration,
) (worker.Notice, error) {
	var (
		notice worker.Notice
		holder sql.NullString
	)

	err := transaction.QueryRowContext(ctx, `SELECT worker_id FROM workload_starts
		WHERE project_id=$1 AND workload_id=$2 AND id=$3`,
		keys.project, keys.workload, keys.start).Scan(&holder)
	if errors.Is(err, sql.ErrNoRows) {
		return notice, workload.ErrNotFound
	}

	if err != nil {
		return notice, fmt.Errorf("read workload start: %w", err)
	}

	err = s.lockAbove(ctx, transaction, holder, keys.workload)
	if err != nil {
		return notice, err
	}

	var (
		state  workload.StartState
		now    sql.NullString
		marked dialect.Time
	)

	err = transaction.QueryRowContext(ctx, `SELECT state, worker_id, stop_requested_at
		FROM workload_starts WHERE id=$1`+s.database.ForUpdate(), keys.start).Scan(&state, &now, &marked)
	if err != nil {
		return notice, fmt.Errorf("lock workload start: %w", err)
	}

	switch {
	case now != holder:
		return notice, errMoved
	case state == workload.StartEnded || !marked.IsZero():
		return notice, nil
	case state == workload.StartClaimed:
		return s.markStop(ctx, transaction, keys.start, holder.String, grace)
	default:
		return notice, s.endUnclaimed(ctx, transaction, keys.start, grace)
	}
}

// lockAbove holds the rows that come before a start's: its worker, if it has one,
// and its workload.
func (s Store) lockAbove(
	ctx context.Context, transaction *sql.Tx, holder sql.NullString, parent string,
) error {
	if holder.Valid {
		_, err := s.lockWorker(ctx, transaction, holder.String)
		if err != nil {
			return err
		}
	}

	return s.lockWorkload(ctx, transaction, parent)
}

// markStop numbers the stop of a claimed start for its worker.
func (s Store) markStop(
	ctx context.Context, transaction *sql.Tx, start, holder string, grace time.Duration,
) (worker.Notice, error) {
	var notice worker.Notice

	number, err := nextControl(ctx, transaction, holder)
	if err != nil {
		return notice, err
	}

	_, err = transaction.ExecContext(ctx, `UPDATE workload_starts SET stop_requested_at=$2,
		stop_reason=$3, termination_grace=$4, stop_control_no=$5, revision=revision+1
		WHERE id=$1`,
		start, s.database.TimeValue(time.Now()), worker.RequestedStop, int64(grace), number)
	if err != nil {
		return notice, fmt.Errorf("mark the start to stop: %w", err)
	}

	notice.Number = number
	notice.WorkerID, err = s.database.PublicID("worker", holder)

	return notice, err
}

// nextControl hands out the next control number of a locked worker. Claims and
// stops share one sequence.
func nextControl(ctx context.Context, transaction *sql.Tx, key string) (int64, error) {
	var number int64

	err := transaction.QueryRowContext(ctx,
		"UPDATE workers SET control_no=control_no+1 WHERE id=$1 RETURNING control_no", key).
		Scan(&number)
	if err != nil {
		return 0, fmt.Errorf("number the worker's next instruction: %w", err)
	}

	return number, nil
}

// endUnclaimed ends a start that no worker has claimed. No virtual machine can
// exist for it, so its command never ran and its output is empty.
func (s Store) endUnclaimed(
	ctx context.Context, transaction *sql.Tx, start string, grace time.Duration,
) error {
	for _, stream := range []workload.Stream{workload.Stdout, workload.Stderr} {
		err := s.sealStream(ctx, transaction, start, stream, 0, false)
		if err != nil {
			return err
		}
	}

	_, err := transaction.ExecContext(
		ctx,
		`UPDATE workload_starts SET state='ended',
		stop_requested_at=$2, stop_reason=$3, termination_grace=$4, outcome=$5, ended_at=$2,
		had_creation_marker=$6, revision=revision+1 WHERE id=$1`,
		start,
		s.database.TimeValue(time.Now()),
		worker.RequestedStop,
		int64(grace),
		worker.Stopped,
		false,
	)
	if err != nil {
		return fmt.Errorf("stop the start: %w", err)
	}

	return nil
}
