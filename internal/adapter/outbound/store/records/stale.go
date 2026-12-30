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
)

// reservedStart is a reservation to judge, as a read without locks found it.
type reservedStart struct{ key, holder, parent string }

// WithdrawStale takes back each reservation that has gone silent or got no
// further at now, as [worker.Reservation.Judge] says for a server that has
// watched since watching. A silent worker leaves the start as it was. A
// preparation that got no further delays the next try, as a refusal does.
//
// A worker that reports and hasn't listed the start also gets the mark that it
// takes no work. That only happens while Temporal answers, and counts from
// answering, which is zero while it doesn't.
func (s Store) WithdrawStale(ctx context.Context, now, watching, answering time.Time) error {
	reserved, err := s.reservedStarts(ctx)
	if err != nil {
		return err
	}

	var failed []error

	for _, start := range reserved {
		failed = append(failed, s.database.Transaction(ctx, func(transaction *sql.Tx) error {
			return s.judge(ctx, transaction, start, look{now, watching, answering})
		}))
	}

	return errors.Join(failed...)
}

func (s Store) reservedStarts(ctx context.Context) ([]reservedStart, error) {
	rows, err := s.database.DB.QueryContext(
		ctx,
		`SELECT id, worker_id, workload_id FROM workload_starts
		WHERE state='reserved' ORDER BY workload_id`,
	)
	if err != nil {
		return nil, fmt.Errorf("list the reservations: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var reserved []reservedStart

	for rows.Next() {
		var start reservedStart

		err = rows.Scan(&start.key, &start.holder, &start.parent)
		if err != nil {
			return nil, fmt.Errorf("read a reservation: %w", err)
		}

		reserved = append(reserved, start)
	}

	return reserved, errors.Join(rows.Err())
}

// look is one look at the reservations.
type look struct{ now, watching, answering time.Time }

// judge reads a reservation again under its locks, and takes it back if it's
// due. One that has changed meanwhile waits for the next look.
func (s Store) judge(
	ctx context.Context, transaction *sql.Tx, start reservedStart, seen look,
) error {
	_, err := s.lockWorker(ctx, transaction, start.holder)
	if err == nil {
		err = s.lockWorkload(ctx, transaction, start.parent)
	}

	if err != nil {
		return err
	}

	reservation, err := s.readReservation(ctx, transaction, start)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}

	if err != nil {
		return err
	}

	verdict := reservation.Judge(seen.now, seen.watching)
	// Without Temporal, the worker can't have got the start.
	if verdict == worker.Unlisted && (seen.answering.IsZero() ||
		reservation.Judge(seen.now, seen.answering) != worker.Unlisted) {
		return nil
	}

	return s.act(ctx, transaction, start, verdict, seen.now)
}

func (s Store) readReservation(
	ctx context.Context, transaction *sql.Tx, start reservedStart,
) (worker.Reservation, error) {
	var reserved, reported, progressed dialect.Time

	err := transaction.QueryRowContext(ctx, `SELECT s.reserved_at, k.reported_at,
		CASE WHEN s.listed_no=s.reservation_no THEN s.progressed_at END
		FROM workload_starts s JOIN workers k ON k.id=s.worker_id
		WHERE s.id=$1 AND s.worker_id=$2 AND s.state='reserved' AND k.removed_at IS NULL`+
		s.database.ForUpdate(), start.key, start.holder).Scan(&reserved, &reported, &progressed)
	if err != nil {
		return worker.Reservation{}, fmt.Errorf("lock the reservation: %w", err)
	}

	return worker.Reservation{
		ReservedAt: reserved.Time, ReportedAt: reported.Time, ProgressedAt: progressed.Time,
	}, nil
}

func (s Store) act(
	ctx context.Context, transaction *sql.Tx, start reservedStart, verdict worker.Verdict,
	now time.Time,
) error {
	switch verdict {
	case worker.Keeps:
		return nil
	case worker.Silent:
		return s.withdraw(ctx, transaction, start.key)
	case worker.Stalled:
		return s.withdrawFailed(ctx, transaction, start.key, start.holder, worker.NoProgress, "")
	// The start did nothing wrong, so this doesn't delay its next try.
	case worker.Unlisted:
		_, err := transaction.ExecContext(
			ctx,
			"UPDATE workers SET not_polling_since=$2 WHERE id=$1",
			start.holder,
			s.database.TimeValue(now),
		)
		if err != nil {
			return fmt.Errorf("mark the worker that takes no work: %w", err)
		}

		return s.withdraw(ctx, transaction, start.key)
	default:
		return nil
	}
}
