// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

var errCommand = errors.New("the stored command of the start isn't a list of words")

// claimRow is what a claim reads of a locked start.
type claimRow struct {
	state                     workload.StartState
	holder, outcome, reason   sql.NullString
	reservation, run, control sql.NullInt64
	limit                     sql.NullInt64
	claimed, deadline, stop   dialect.Time
	command                   string
	ttl                       int64
}

// claimKeys are a claim in the database's spelling.
type claimKeys struct {
	start, worker string
	claim         worker.Claim
}

// Claim gives a reserved start to the worker that asks with its current run,
// which alone lets that worker boot it. A claim that the worker has already made
// gets the same receipt again, together with a stop that has come since. A start
// that has ended gets its disposition. Every other claim is
// [worker.ErrClaimRefused]. The receipt comes only after the commit.
func (s Store) Claim(ctx context.Context, claim worker.Claim) (worker.ClaimAnswer, error) {
	var answer worker.ClaimAnswer

	start, startErr := s.database.ID("workload_start", claim.StartID)
	holder, holderErr := s.database.ID("worker", claim.WorkerID)

	err := errors.Join(startErr, holderErr)
	if err != nil {
		return answer, err
	}

	keys := claimKeys{start: start, worker: holder, claim: claim}

	err = s.database.Transaction(ctx, func(transaction *sql.Tx) error {
		var err error

		answer, err = s.claim(ctx, transaction, keys)

		return err
	})
	if err != nil {
		return worker.ClaimAnswer{}, err
	}

	return answer, nil
}

func (s Store) claim(
	ctx context.Context, transaction *sql.Tx, keys claimKeys,
) (worker.ClaimAnswer, error) {
	var none worker.ClaimAnswer

	last, err := s.lockCurrent(ctx, transaction, keys)
	if err != nil {
		return none, err
	}

	parent, row, err := s.lockForClaim(ctx, transaction, keys.start)
	if err != nil {
		return none, err
	}

	switch {
	case row.state == workload.StartEnded:
		none.Ended = &worker.Disposition{Outcome: row.outcome.String, Reason: row.reason.String}

		return none, nil
	// A run gets a receipt only once it has registered. Until then, the run before
	// it may still have the same one.
	case last.removed || !row.names(keys) || keys.claim.Run != uint64(max(last.run, 0)):
		return none, worker.ErrClaimRefused
	// The receipt comes before any look at a stop or a hold. Otherwise, a lost
	// answer would leave a start that nobody ends.
	case row.claimedBy(keys.claim.Run):
		return row.answer()
	case row.open():
		return s.newClaim(ctx, transaction, keys, parent, row.limit)
	default:
		return none, worker.ErrClaimRefused
	}
}

// lockCurrent holds the claim's worker. An older run gets nothing once a newer
// one has registered.
func (s Store) lockCurrent(
	ctx context.Context, transaction *sql.Tx, keys claimKeys,
) (lastReport, error) {
	last, err := s.lockWorker(ctx, transaction, keys.worker)
	if errors.Is(err, sql.ErrNoRows) ||
		err == nil && keys.claim.Run < uint64(max(last.run, 0)) {
		return last, worker.ErrClaimRefused
	}

	return last, err
}

// lockForClaim locks the workload of a start and then the start.
func (s Store) lockForClaim(
	ctx context.Context, transaction *sql.Tx, start string,
) (string, claimRow, error) {
	var none claimRow

	parent, err := startWorkload(ctx, transaction, start)
	if err == nil {
		err = s.lockWorkload(ctx, transaction, parent)
	}

	if err != nil {
		return "", none, err
	}

	row, err := s.claimRow(ctx, transaction, start)

	return parent, row, err
}

// names says whether the start names the claim's worker and reservation.
func (r claimRow) names(keys claimKeys) bool {
	return r.holder.String == keys.worker &&
		uint64(max(r.reservation.Int64, 0)) == keys.claim.Reservation
}

// claimedBy says whether the start has a claim of this run or an earlier one.
func (r claimRow) claimedBy(run uint64) bool {
	return r.state == workload.StartClaimed && uint64(max(r.run.Int64, 0)) <= run
}

// open says whether the start can take a new claim.
func (r claimRow) open() bool {
	return r.state == workload.StartReserved && r.stop.IsZero()
}

// newClaim stores a claim in one transaction: the run, the control number, the
// time, the deadline and the workload's first claim. A workload that somebody
// wants to terminate takes none.
func (s Store) newClaim(
	ctx context.Context, transaction *sql.Tx, keys claimKeys, parent string,
	limit sql.NullInt64,
) (worker.ClaimAnswer, error) {
	var none worker.ClaimAnswer

	now := time.Now()

	var deadline time.Time
	if limit.Valid {
		deadline = now.Add(time.Duration(limit.Int64))
	}

	// The disks are on this worker from here on.
	err := dialect.WriteOne(transaction.QueryRowContext(ctx, `UPDATE workloads SET
		first_claimed_at=coalesce(first_claimed_at, $2), worker_id=$3,
		state=CASE WHEN state IN ('waiting','exited') THEN 'provisioning' ELSE state END,
		revision=revision+1 WHERE id=$1 AND termination_requested_at IS NULL
		AND state NOT IN ('terminating','terminated','lost','quarantined') RETURNING id`,
		parent, s.database.TimeValue(now), keys.worker), worker.ErrClaimRefused)
	if err != nil {
		return none, err
	}

	number, err := nextControl(ctx, transaction, keys.worker)
	if err != nil {
		return none, err
	}

	_, err = transaction.ExecContext(ctx, `UPDATE workload_starts SET state='claimed',
		claimed_at=$2, claim_run=$3, claim_control_no=$4, deadline_at=$5, revision=revision+1
		WHERE id=$1`, keys.start, s.database.TimeValue(now), keys.claim.Run, number,
		s.database.TimeValue(deadline))
	if err != nil {
		return none, fmt.Errorf("claim the start: %w", err)
	}

	// Read back, so that each repetition gets these very values.
	row, err := s.claimRow(ctx, transaction, keys.start)
	if err != nil {
		return none, err
	}

	return row.answer()
}

func (s Store) claimRow(ctx context.Context, transaction *sql.Tx, start string) (claimRow, error) {
	var row claimRow

	err := transaction.QueryRowContext(ctx, `SELECT state, worker_id, outcome, reason,
		reservation_no, claim_run, claim_control_no, active_deadline, claimed_at, deadline_at,
		stop_requested_at, command,
		(SELECT ttl FROM workloads WHERE workloads.id=workload_starts.workload_id)
		FROM workload_starts WHERE id=$1`+s.database.ForUpdate(), start).
		Scan(&row.state, &row.holder, &row.outcome, &row.reason, &row.reservation, &row.run,
			&row.control, &row.limit, &row.claimed, &row.deadline, &row.stop, &row.command,
			&row.ttl)
	if err != nil {
		return row, fmt.Errorf("lock the start for a claim: %w", err)
	}

	return row, nil
}

// answer is the receipt of a claim. The time to live counts from the claim.
func (r claimRow) answer() (worker.ClaimAnswer, error) {
	var command []string

	// The error of the decoder could quote the command, which can hold private data.
	if json.Unmarshal([]byte(r.command), &command) != nil {
		return worker.ClaimAnswer{}, errCommand
	}

	return worker.ClaimAnswer{Ended: nil, Command: command, Receipt: worker.Receipt{
		Control: r.control.Int64, Run: uint64(max(r.run.Int64, 0)), ClaimedAt: r.claimed.Time,
		Deadline: r.deadline.Time, ExpiresAt: r.claimed.Add(time.Duration(r.ttl)),
		Stopped: !r.stop.IsZero(),
	}}, nil
}
