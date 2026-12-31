// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Claims takes what a worker says and asks about the starts that it holds, on the
// server.
type Claims struct {
	store  ClaimStore
	tokens CredentialTokens
}

// NewClaims changes the starts in d.Store.
func NewClaims(d Deps) Claims { return Claims{store: d.Store, tokens: d.CredentialTokens} }

// Claim gives a reserved start to the worker that asks with its current run,
// which alone lets that worker boot it. A claim that the worker has already made
// gets the same receipt again, together with a stop that has come since. A start
// that has ended gets its disposition. Every other claim is
// [workloads.ErrClaimRefused]. The receipt comes only after the commit.
func (c Claims) Claim(ctx context.Context, claim workloads.Claim) (workloads.ClaimAnswer, error) {
	var answer workloads.ClaimAnswer

	err := c.store.InTx(ctx, func(ctx context.Context) error {
		// An older run gets nothing once a newer one has registered.
		worker, err := c.sender(
			ctx,
			claim.WorkerID,
			func(run int64) bool { return claim.Run >= run },
		)
		if err != nil {
			return err
		}

		workload, start, err := c.lockStart(ctx, claim.StartID)
		if err != nil {
			return err
		}

		switch domain.Hold(domain.ClaimMessage, start, worker, claim) {
		case domain.Repeats:
			answer, err = standingAnswer(start, workload)

			return err
		case domain.Holds:
			answer, err = c.newClaim(ctx, claim, workload, start)

			return err
		case domain.NotHeld:
		}

		return workloads.ErrClaimRefused
	})
	if err != nil {
		return workloads.ClaimAnswer{}, err
	}

	return answer, nil
}

// standingAnswer is what a repeated claim gets: the end of the start, or its receipt.
// The workload's time to live counts from its first claim.
func standingAnswer(
	start domain.StartRecord, workload workloads.WorkloadRecord,
) (workloads.ClaimAnswer, error) {
	var answer workloads.ClaimAnswer

	if start.State == workloads.StartEnded {
		answer.Ended = &workloads.Disposition{Outcome: string(start.Outcome), Reason: start.Reason}

		return answer, nil
	}

	var spec struct {
		LLMProfile string                  `json:"llmProfile"`
		Workspace  *workloads.JobWorkspace `json:"workspace"`
	}

	receipt := start.Receipt()
	if json.Unmarshal([]byte(start.Command), &receipt.Command) != nil ||
		json.Unmarshal([]byte(workload.Spec), &spec) != nil {
		return answer, errClaimSpec
	}

	receipt.LLMProfile, receipt.Workspace = spec.LLMProfile, spec.Workspace
	if workload.TTL > 0 {
		receipt.ExpiresAt = workload.FirstClaimedAt.Add(workload.TTL).UTC()
	}

	answer.Receipt = receipt

	return answer, nil
}

var errClaimSpec = errors.New("the stored workload command or spec is invalid")

// RecordWorkspace keeps what the workspace of a claimed start's workload started
// with. The first answer stays, so a later start changes nothing.
func (c Claims) RecordWorkspace(
	ctx context.Context, claim workloads.Claim, status workloads.WorkspaceStatus,
) error {
	return c.held(ctx, domain.CredentialsMessage, claim, func(
		ctx context.Context, _ domain.WorkerRow, workload workloads.WorkloadRecord,
		_ domain.StartRecord,
	) error {
		if workload.Workspace.Commit != "" {
			return nil
		}

		return errors.Join(c.store.SaveWorkspace(ctx, workload.ID, status))
	})
}

// newClaim stores a claim: the run, the control number, the time, the deadline
// and the workload's first claim.
func (c Claims) newClaim(
	ctx context.Context, claim workloads.Claim, workload workloads.WorkloadRecord,
	start domain.StartRecord,
) (workloads.ClaimAnswer, error) {
	var none workloads.ClaimAnswer

	if !domain.Claimable(workload) {
		return none, workloads.ErrClaimRefused
	}

	number, err := c.store.NextControl(ctx, claim.WorkerID)
	if err != nil {
		return none, err
	}

	// The stores keep microseconds, so the expiry of this answer and of each
	// repetition is the same.
	now := time.Now().Truncate(time.Microsecond)
	start, workload = domain.ClaimStart(start, workload, claim, number, now)

	err = c.store.SaveWorkload(ctx, workload)
	if err == nil {
		err = c.store.SaveStart(ctx, start)
	}

	if err == nil {
		// Read back, so that each repetition gets these very values.
		start, err = c.store.LockStart(ctx, claim.StartID)
	}

	if err != nil {
		return none, err
	}

	return standingAnswer(start, workload)
}

// sender locks the worker that sends a message, if its run may still send one.
func (c Claims) sender(
	ctx context.Context, workerID string, current func(run int64) bool,
) (domain.WorkerRow, error) {
	worker, err := c.store.LockWorker(ctx, workerID)
	if errors.Is(err, workloads.ErrWorkerNotFound) || err == nil && !current(worker.Run) {
		return worker, workloads.ErrClaimRefused
	}

	return worker, errors.Join(err)
}

// lockStart locks the workload of a start and then the start.
func (c Claims) lockStart(
	ctx context.Context, startID string,
) (workloads.WorkloadRecord, domain.StartRecord, error) {
	var (
		workload workloads.WorkloadRecord
		start    domain.StartRecord
	)

	parent, err := c.store.StartWorkload(ctx, startID)
	if err == nil {
		workload, err = c.store.LockWorkload(ctx, parent)
	}

	if err == nil {
		start, err = c.store.LockStart(ctx, startID)
	}

	if err != nil {
		return workload, start, fmt.Errorf("lock the start: %w", err)
	}

	return workload, start, nil
}

// held runs act with the locks of the worker, the workload and the start held, if
// the message can act on the start. A repeated message gets its answer, which is
// no error.
func (c Claims) held(
	ctx context.Context, message domain.Message, claim workloads.Claim,
	act func(ctx context.Context, worker domain.WorkerRow, workload workloads.WorkloadRecord,
		start domain.StartRecord) error,
) error {
	return c.store.InTx(ctx, func(ctx context.Context) error {
		worker, err := c.sender(
			ctx,
			claim.WorkerID,
			func(run int64) bool { return claim.Run == run },
		)
		if err != nil {
			return err
		}

		workload, start, err := c.lockStart(ctx, claim.StartID)
		if err != nil {
			return err
		}

		switch domain.Hold(message, start, worker, claim) {
		case domain.Holds:
			return act(ctx, worker, workload, start)
		case domain.Repeats:
			return nil
		case domain.NotHeld:
		}

		return workloads.ErrClaimRefused
	})
}
