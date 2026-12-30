// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// StartWorkload returns the workload of a start, which never changes.
func (s *Store) StartWorkload(ctx context.Context, startID string) (string, error) {
	start, err := s.db.ID("workload_start", startID)
	if err != nil {
		return "", err
	}

	var parent string

	err = s.scan(ctx, []any{&parent}, "SELECT workload_id FROM workload_starts WHERE id=$1", start)
	if errors.Is(err, sql.ErrNoRows) {
		return "", workloads.ErrWorkloadNotFound
	}

	if err != nil {
		return "", fmt.Errorf("read workload start: %w", err)
	}

	return s.db.PublicID("workload", parent)
}

// LockStart holds a start's row, and returns the start with its output streams.
func (s *Store) LockStart(ctx context.Context, startID string) (domain.StartRecord, error) {
	var none domain.StartRecord

	key, err := s.db.ID("workload_start", startID)
	if err != nil {
		return none, err
	}

	// The lock comes first, because PostgreSQL can't lock the side of a join that
	// may be missing. No stream changes without it.
	err = s.writeOne(ctx, workloads.ErrWorkloadNotFound,
		"SELECT id FROM workload_starts WHERE id=$1"+s.db.ForUpdate(), key)
	if err != nil {
		return none, err
	}

	return s.readStart(ctx, "", nil, "WHERE s.id=$1", key)
}
