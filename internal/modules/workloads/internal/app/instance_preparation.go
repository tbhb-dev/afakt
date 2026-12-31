// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Preparation returns what a worker needs to prepare the instance that it holds with
// this reservation, reserved or claimed. Another worker's instance is
// [workloads.ErrWorkloadNotFound], as one that doesn't exist. Every other sender, and
// an instance with a stop, gets [workloads.ErrClaimRefused] before anything of the
// workload counts.
func (c Claims) Preparation(
	ctx context.Context, claim workloads.Claim,
) (workloads.Preparation, error) {
	var none workloads.Preparation

	row, err := c.store.ReadPreparation(ctx, claim)

	switch {
	case err != nil:
		return none, errors.Join(err)
	case row.Instance.WorkerID != claim.WorkerID:
		return none, workloads.ErrWorkloadNotFound
	case domain.Hold(domain.PreparationMessage, row.Instance, row.Worker, claim) != domain.Holds:
		return none, workloads.ErrClaimRefused
	case row.Needs.ImageDigest == "":
		return none, workloads.ErrImageNotResolved
	case row.Unreadable != nil:
		return none, row.Unreadable
	default:
		row.Needs.WorkloadID = row.Instance.WorkloadID

		return row.Needs, nil
	}
}
