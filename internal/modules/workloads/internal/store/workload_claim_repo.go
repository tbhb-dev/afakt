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

// InstanceWorkload returns the workload of an instance, which never changes.
func (s *Store) InstanceWorkload(ctx context.Context, instanceID string) (string, error) {
	instance, err := s.db.ID("workload_instance", instanceID)
	if err != nil {
		return "", err
	}

	var parent string

	err = s.scan(
		ctx,
		[]any{&parent},
		"SELECT workload_id FROM workload_instances WHERE id=$1",
		instance,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return "", workloads.ErrWorkloadNotFound
	}

	if err != nil {
		return "", fmt.Errorf("read workload instance: %w", err)
	}

	return s.db.PublicID("workload", parent)
}

// LockInstance holds an instance's row, and returns the instance with its output streams.
func (s *Store) LockInstance(
	ctx context.Context,
	instanceID string,
) (domain.InstanceRecord, error) {
	var none domain.InstanceRecord

	key, err := s.db.ID("workload_instance", instanceID)
	if err != nil {
		return none, err
	}

	// The lock comes first, because PostgreSQL can't lock the side of a join that
	// may be missing. No stream changes without it.
	err = s.writeOne(ctx, workloads.ErrWorkloadNotFound,
		"SELECT id FROM workload_instances WHERE id=$1"+s.db.ForUpdate(), key)
	if err != nil {
		return none, err
	}

	return s.readInstance(ctx, "", nil, "WHERE s.id=$1", key)
}
