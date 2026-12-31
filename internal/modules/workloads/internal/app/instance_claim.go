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

// Claims takes what a worker says and asks about the instances that it holds, on the
// server. It also answers the two questions about the tokens of an instance.
type Claims struct {
	store  ClaimStore
	tokens CredentialTokens
}

// NewClaims changes the instances in d.Store.
func NewClaims(d Deps) Claims { return Claims{store: d.Store, tokens: d.CredentialTokens} }

// Claim gives a reserved instance to the worker that asks with its current run,
// which alone lets that worker boot it. A claim that the worker has already made
// gets the same receipt again, together with a stop that has come since. An instance
// that has ended gets its disposition. A claim of a run below the newest is
// [workloads.ErrRunSuperseded], one of another worker's instance is
// [workloads.ErrWorkloadNotFound], and every other claim is
// [workloads.ErrClaimRefused]. The receipt comes only after the commit.
func (c Claims) Claim(ctx context.Context, claim workloads.Claim) (workloads.ClaimAnswer, error) {
	var answer workloads.ClaimAnswer

	err := c.store.InTx(ctx, func(ctx context.Context) error {
		// In this transaction, so that of two programs of one worker only the one with
		// the newer run gets a receipt, also when both claim at once.
		worker, err := c.sender(ctx, claim.WorkerID)
		if err == nil && claim.Run < worker.Run {
			err = workloads.ErrRunSuperseded
		}

		if err != nil {
			return err
		}

		workload, instance, err := c.lockOwnInstance(ctx, claim)
		if err != nil {
			return err
		}

		switch domain.Hold(domain.ClaimMessage, instance, worker, claim) {
		case domain.Repeats:
			answer, err = standingAnswer(instance, workload)

			return err
		case domain.Holds:
			answer, err = c.newClaim(ctx, claim, workload, instance)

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

// standingAnswer is what a repeated claim gets: the end of the instance, or its receipt.
// The workload's time to live counts from its first claim.
func standingAnswer(
	instance domain.InstanceRecord, workload workloads.WorkloadRecord,
) (workloads.ClaimAnswer, error) {
	var answer workloads.ClaimAnswer

	if instance.State == workloads.InstanceEnded {
		answer.Ended = &workloads.Disposition{
			Outcome: string(instance.Outcome),
			Reason:  instance.Reason,
		}

		return answer, nil
	}

	var spec workloads.JobSpec

	receipt := instance.Receipt()
	if json.Unmarshal([]byte(instance.Command), &receipt.Command) != nil ||
		json.Unmarshal([]byte(workload.Spec), &spec) != nil {
		return answer, errClaimSpec
	}

	receipt.LLMProfile, receipt.Workspace = spec.LLMProfile, spec.Workspace
	receipt.StdinContent = stdinContent(spec)

	if workload.TTL > 0 {
		receipt.ExpiresAt = workload.FirstClaimedAt.Add(workload.TTL).UTC()
	}

	answer.Receipt = receipt

	return answer, nil
}

// stdinContent is the stored input of the main container, or nil.
func stdinContent(spec workloads.JobSpec) *workloads.ContentRef {
	if len(spec.Containers) == 0 {
		return nil
	}

	return spec.Containers[0].StdinContent
}

var errClaimSpec = errors.New("the stored workload command or spec is invalid")

// RecordWorkspace keeps what the workspace of a claimed instance's workload
// started with. The first answer stays, so a later instance changes nothing.
func (c Claims) RecordWorkspace(
	ctx context.Context, workloadID string, number int64, status workloads.WorkspaceStatus,
) error {
	return c.store.InTx(ctx, func(ctx context.Context) error {
		workload, err := c.store.LockWorkload(ctx, workloadID)
		if err != nil {
			if errors.Is(err, workloads.ErrWorkloadNotFound) {
				return workloads.ErrInstanceNotCurrent
			}

			return err
		}

		_, err = c.unstopped(ctx, workloadID, number)
		if err != nil {
			return err
		}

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
	instance domain.InstanceRecord,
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
	instance, workload = domain.ClaimInstance(instance, workload, claim, number, now)

	err = c.store.SaveWorkload(ctx, workload)
	if err == nil {
		err = c.store.SaveInstance(ctx, instance)
	}

	if err == nil {
		// Read back, so that each repetition gets these very values.
		instance, err = c.store.LockInstance(ctx, claim.InstanceID)
	}

	if err != nil {
		return none, err
	}

	return standingAnswer(instance, workload)
}

// sender locks the worker that sends a message.
func (c Claims) sender(ctx context.Context, workerID string) (domain.WorkerRow, error) {
	worker, err := c.store.LockWorker(ctx, workerID)

	if errors.Is(err, workloads.ErrWorkerNotFound) {
		return worker, workloads.ErrClaimRefused
	}

	return worker, errors.Join(err)
}

// lockOwnInstance locks the instance that the sender names. Another worker's instance
// is one that doesn't exist.
func (c Claims) lockOwnInstance(
	ctx context.Context, claim workloads.Claim,
) (workloads.WorkloadRecord, domain.InstanceRecord, error) {
	workload, instance, err := c.lockInstance(ctx, claim.InstanceID)
	if err == nil && instance.WorkerID != claim.WorkerID {
		err = workloads.ErrWorkloadNotFound
	}

	return workload, instance, err
}

// lockInstance locks the workload of an instance and then the instance.
func (c Claims) lockInstance(
	ctx context.Context, instanceID string,
) (workloads.WorkloadRecord, domain.InstanceRecord, error) {
	var (
		workload workloads.WorkloadRecord
		instance domain.InstanceRecord
	)

	parent, err := c.store.InstanceWorkload(ctx, instanceID)
	if err == nil {
		workload, err = c.store.LockWorkload(ctx, parent)
	}

	if err == nil {
		instance, err = c.store.LockInstance(ctx, instanceID)
	}

	if err != nil {
		return workload, instance, fmt.Errorf("lock the instance: %w", err)
	}

	return workload, instance, nil
}

// held runs act with the locks of the worker, the workload and the instance held, if
// the message can act on the instance. A repeated message gets its answer, which is
// no error.
func (c Claims) held(
	ctx context.Context, message domain.Message, claim workloads.Claim,
	act func(ctx context.Context, worker domain.WorkerRow, workload workloads.WorkloadRecord,
		instance domain.InstanceRecord) error,
) error {
	return c.store.InTx(ctx, func(ctx context.Context) error {
		worker, err := c.sender(ctx, claim.WorkerID)
		if err != nil {
			return err
		}

		workload, instance, err := c.lockOwnInstance(ctx, claim)
		if err != nil {
			return err
		}

		switch domain.Hold(message, instance, worker, claim) {
		case domain.Holds:
			return act(ctx, worker, workload, instance)
		case domain.Repeats:
			return nil
		case domain.NotHeld:
		}

		return workloads.ErrClaimRefused
	})
}
