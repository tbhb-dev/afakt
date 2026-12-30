// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// ReportAnswer returns what the answer to a saved report says: every stop that's
// pending for the worker, and a stop for each entry that the server doesn't know,
// that has ended, or that has another reservation. It holds the worker's row, so
// that no stop gets a number between the control number and the list.
func (s Store) ReportAnswer(ctx context.Context, report worker.Report) (worker.Answer, error) {
	var answer worker.Answer

	key, err := s.database.ID("worker", report.ID)
	if err != nil {
		return answer, err
	}

	err = s.database.Transaction(ctx, func(transaction *sql.Tx) error {
		last, err := s.lockWorker(ctx, transaction, key)
		if err != nil {
			return err
		}

		if last.run != int64(report.Run) || last.sequence != int64(report.Sequence) {
			answer.Replaced = true

			return nil
		}

		err = transaction.QueryRowContext(ctx,
			"SELECT control_no FROM workers WHERE id=$1", key).Scan(&answer.Control)
		if err != nil {
			return fmt.Errorf("read the control number: %w", err)
		}

		answer.Stops, err = s.pendingStops(ctx, transaction, key)
		if err != nil {
			return err
		}

		answer.Reserved, err = s.reserved(ctx, transaction, key)
		if err != nil {
			return err
		}

		return s.stopUnknown(ctx, transaction, key, report.Starts, &answer)
	})

	return answer, err
}

// pendingStops returns the stops of a worker's starts that haven't ended, in the
// order of their numbers.
func (s Store) pendingStops(
	ctx context.Context, transaction *sql.Tx, key string,
) ([]worker.Stop, error) {
	rows, err := transaction.QueryContext(ctx, `SELECT id, reservation_no, stop_control_no,
		stop_reason, termination_grace FROM workload_starts
		WHERE worker_id=$1 AND state<>'ended' AND stop_requested_at IS NOT NULL
		ORDER BY stop_control_no`, key)
	if err != nil {
		return nil, fmt.Errorf("list the stops: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var stops []worker.Stop

	for rows.Next() {
		var (
			identifier, reason string
			reservation        int64
			number, grace      sql.NullInt64
		)

		err = rows.Scan(&identifier, &reservation, &number, &reason, &grace)
		if err == nil {
			identifier, err = s.database.PublicID("workload_start", identifier)
		}

		if err != nil {
			return nil, fmt.Errorf("read a stop: %w", err)
		}

		stop := worker.Stop{
			StartID: identifier, Reservation: uint64(max(reservation, 0)), Number: number.Int64,
			Reason: reason, Grace: worker.DefaultTerminationGrace, Unknown: false,
		}
		if grace.Valid {
			stop.Grace = time.Duration(grace.Int64)
		}

		stops = append(stops, stop)
	}

	return stops, errors.Join(rows.Err())
}

// reserved returns the starts that are reserved for a worker and that nobody has
// stopped, the oldest reservation first. It stops at what one answer can have.
func (s Store) reserved(
	ctx context.Context, transaction *sql.Tx, key string,
) ([]worker.Offer, error) {
	rows, err := transaction.QueryContext(ctx, `SELECT id, reservation_no FROM workload_starts
		WHERE worker_id=$1 AND state='reserved' AND stop_requested_at IS NULL
		ORDER BY reserved_at, id LIMIT 128`, key)
	if err != nil {
		return nil, fmt.Errorf("list the reservations: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var offers []worker.Offer

	for rows.Next() {
		var (
			identifier  string
			reservation int64
		)

		err = rows.Scan(&identifier, &reservation)
		if err == nil {
			identifier, err = s.database.PublicID("workload_start", identifier)
		}

		if err != nil {
			return nil, fmt.Errorf("read a reservation: %w", err)
		}

		offers = append(offers, worker.Offer{
			StartID: identifier, Reservation: uint64(max(reservation, 0)),
		})
	}

	return offers, errors.Join(rows.Err())
}

// stopUnknown adds a stop for each entry whose start and reservation aren't a
// current one of the worker, so that it removes only that virtual machine.
func (s Store) stopUnknown(
	ctx context.Context, transaction *sql.Tx, key string, entries []worker.StartReport,
	answer *worker.Answer,
) error {
	for _, entry := range entries {
		current, err := s.isCurrent(ctx, transaction, key, entry)
		if err != nil {
			return err
		}

		stop := worker.Stop{
			StartID: entry.ID, Reservation: entry.Reservation, Number: 0,
			Reason: worker.UnknownStart, Grace: worker.DefaultTerminationGrace, Unknown: true,
		}
		if !current && !slices.Contains(answer.Stops, stop) {
			answer.Stops = append(answer.Stops, stop)
		}
	}

	return nil
}

// isCurrent says whether the worker holds this start with this reservation now.
func (s Store) isCurrent(
	ctx context.Context, transaction *sql.Tx, key string, entry worker.StartReport,
) (bool, error) {
	start, err := s.database.ID("workload_start", entry.ID)
	if err != nil {
		return false, err
	}

	var state workload.StartState

	err = transaction.QueryRowContext(ctx, `SELECT state FROM workload_starts
		WHERE id=$1 AND worker_id=$2 AND reservation_no=$3`,
		start, key, entry.Reservation).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("read reported start: %w", err)
	}

	return state == workload.StartReserved || state == workload.StartClaimed, nil
}
