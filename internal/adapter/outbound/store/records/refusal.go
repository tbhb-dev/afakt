// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Refuse takes a worker's word that it doesn't take a reserved start. With a
// reason that no worker can get past, the start ends as failed. With every
// other, the server withdraws the reservation, keeps the reason with the
// worker's name, and delays the next try. Both give the room back. A repeated
// refusal changes nothing, and one of a claimed start is
// [worker.ErrClaimRefused].
func (s Store) Refuse(ctx context.Context, refusal worker.Refusal) error {
	start, startErr := s.databaseID("workload_start", refusal.StartID)
	holder, holderErr := s.databaseID("worker", refusal.WorkerID)

	err := errors.Join(startErr, holderErr)
	if err != nil {
		return err
	}

	return s.transaction(ctx, func(transaction *sql.Tx) error {
		removed, err := s.lockRun(ctx, transaction, holder, refusal.Run)
		if err != nil {
			return err
		}

		parent, err := startWorkload(ctx, transaction, start)
		if err == nil {
			err = s.lockWorkload(ctx, transaction, parent)
		}

		if err != nil {
			return err
		}

		locked, names, reservation, err := s.lockStart(ctx, transaction, start)
		if err != nil {
			return err
		}

		switch {
		case names != holder || reservation != refusal.Reservation:
			return worker.ErrClaimRefused
		// A repeated refusal finds what the first one did.
		case locked.state == workload.StartEnded || locked.state == workload.StartWithdrawn:
			return nil
		case removed || locked.state != workload.StartReserved:
			return worker.ErrClaimRefused
		}

		return s.refuse(ctx, transaction, start, holder, refusal)
	})
}

func (s Store) refuse(
	ctx context.Context, transaction *sql.Tx, start, holder string, refusal worker.Refusal,
) error {
	reason, message := refusal.Reason, worker.CleanText(refusal.Message)
	if !worker.Permanent(reason) {
		return s.withdrawFailed(ctx, transaction, start, holder, reason, message)
	}

	err := s.failUnclaimed(ctx, transaction, start, reason)
	if err != nil {
		return err
	}

	return keepRefusal(ctx, transaction, start, holder, reason, message)
}

// keepRefusal records why a worker didn't take a start, with the worker's name,
// which stays after the worker and its reservation are gone.
func keepRefusal(
	ctx context.Context, transaction *sql.Tx, start, holder, reason, message string,
) error {
	_, err := transaction.ExecContext(ctx, `UPDATE workload_starts SET refusal_reason=$2,
		refusal_message=$3, refusal_worker_name=(SELECT name FROM workers WHERE id=$4)
		WHERE id=$1`, start, reason, optional(message), holder)
	if err != nil {
		return fmt.Errorf("record the refusal: %w", err)
	}

	return nil
}

// withdraw takes a locked reservation back and frees its room. The start keeps
// its age.
func (s Store) withdraw(ctx context.Context, transaction *sql.Tx, start string) error {
	_, err := transaction.ExecContext(ctx, `UPDATE workload_starts SET state='withdrawn',
		revision=revision+1 WHERE id=$1 AND state='reserved'`, start)
	if err != nil {
		return fmt.Errorf("withdraw the reservation: %w", err)
	}

	return nil
}

// withdrawFailed withdraws the reservation of a start that its worker couldn't
// prepare, and delays the next try, longer after each failure.
func (s Store) withdrawFailed(
	ctx context.Context, transaction *sql.Tx, start, holder, reason, message string,
) error {
	var refusals int

	err := transaction.QueryRowContext(ctx,
		"SELECT refusals FROM workload_starts WHERE id=$1", start).Scan(&refusals)
	if err != nil {
		return fmt.Errorf("count the refusals: %w", err)
	}

	refusals++

	_, err = transaction.ExecContext(ctx,
		"UPDATE workload_starts SET refusals=$2, retry_after=$3 WHERE id=$1",
		start, refusals, s.timeValue(time.Now().Add(worker.RetryDelay(refusals))))
	if err != nil {
		return fmt.Errorf("delay the next try: %w", err)
	}

	err = keepRefusal(ctx, transaction, start, holder, reason, message)
	if err != nil {
		return err
	}

	return s.withdraw(ctx, transaction, start)
}
