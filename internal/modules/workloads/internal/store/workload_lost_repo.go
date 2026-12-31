// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// LockOpenInstance locks the instance of a locked workload that hasn't ended. It's
// false without one.
func (s *Store) LockOpenInstance(
	ctx context.Context, workloadID string,
) (domain.InstanceRecord, bool, error) {
	var none domain.InstanceRecord

	parent, err := s.db.ID("workload", workloadID)
	if err != nil {
		return none, false, err
	}

	var key string

	err = s.scan(ctx, []any{&key}, `SELECT id FROM workload_instances
		WHERE workload_id=$1 AND state<>'ended'`+s.db.ForUpdate(), parent)
	if errors.Is(err, sql.ErrNoRows) {
		return none, false, nil
	}

	if err != nil {
		return none, false, err
	}

	instance, err := s.readInstance(ctx, "", nil, "WHERE s.id=$1", key)

	return instance, err == nil && instance.State != workloads.InstanceEnded, err
}
