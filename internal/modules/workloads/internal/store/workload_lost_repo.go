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

// LockOpenStart locks the start of a locked workload that hasn't ended. It's
// false without one.
func (s *Store) LockOpenStart(
	ctx context.Context, workloadID string,
) (domain.StartRecord, bool, error) {
	var none domain.StartRecord

	parent, err := s.db.ID("workload", workloadID)
	if err != nil {
		return none, false, err
	}

	var key string

	err = s.scan(ctx, []any{&key}, `SELECT id FROM workload_starts
		WHERE workload_id=$1 AND state<>'ended'`+s.db.ForUpdate(), parent)
	if errors.Is(err, sql.ErrNoRows) {
		return none, false, nil
	}

	if err != nil {
		return none, false, err
	}

	start, err := s.readStart(ctx, "", nil, "WHERE s.id=$1", key)

	return start, err == nil && start.State != workloads.StartEnded, err
}
