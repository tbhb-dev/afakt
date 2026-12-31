// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

// ReadCredentials reads an instance, its workload's spec and the row of the
// worker that asks, at one moment.
func (s *Store) ReadCredentials(
	ctx context.Context,
	claim workloads.Claim,
) (app.CredentialRow, error) {
	var row app.CredentialRow

	instance, instanceErr := s.db.ID("workload_instance", claim.InstanceID)
	holder, holderErr := s.db.ID("worker", claim.WorkerID)

	err := errors.Join(instanceErr, holderErr)
	if err != nil {
		return row, err
	}

	var worker workerRowScan

	// SQLite numbers the values as they appear, so the worker comes first.
	row.Instance, err = s.readInstance(ctx, ", w.spec, "+workerRowColumns,
		append([]any{&row.Spec}, worker.targets()...),
		`JOIN workloads w ON w.id=s.workload_id LEFT JOIN workers k ON k.id=$1 WHERE s.id=$2`,
		holder, instance)
	row.Worker = worker.row(claim.WorkerID)

	return row, err
}
