// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/database"
)

// LockWorkerByKey locks the row of the worker that nobody has removed and that
// has this lasting key, and returns its ID.
func (s *Store) LockWorkerByKey(ctx context.Context, key []byte) (string, error) {
	var found string

	err := s.scan(ctx, []any{&found},
		"SELECT id FROM workers WHERE lasting_public_key=$1 AND removed_at IS NULL"+
			s.db.ForUpdate(), key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", workloads.ErrWorkerNotFound
	}

	if err != nil {
		return "", fmt.Errorf("find the worker of a key: %w", err)
	}

	return s.db.PublicID("worker", found)
}

// AddJoinedWorker writes a worker with a lasting key from what it says about
// itself. added is false if another worker has its name or its key.
func (s *Store) AddJoinedWorker(
	ctx context.Context, report workloads.Report, key []byte, at time.Time,
) (bool, error) {
	args, err := s.reportArgs(report, at)
	if err != nil {
		return false, err
	}

	// Without a target, it takes a repeated name and a repeated key alike.
	const insert = "INSERT INTO workers (id,name,revision,is_unschedulable,user_labels," +
		reportFields + ",lasting_public_key) VALUES ($1,$2,1,false,'{}'," + reportValues +
		",$18) ON CONFLICT DO NOTHING RETURNING id"

	err = s.writeOne(ctx, sql.ErrNoRows, insert, append(args, key)...)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("add the worker: %w", err)
	default:
		return true, nil
	}
}

// RenameWorker gives a locked worker the name that it joins with again. It fails
// with [workloads.ErrNameInUse].
func (s *Store) RenameWorker(ctx context.Context, workerID, name string) error {
	key, err := s.db.ID("worker", workerID)
	if err != nil {
		return err
	}

	err = s.writeOne(ctx, workloads.ErrWorkerNotFound,
		"UPDATE workers SET name=$2, updated_at="+s.db.Now()+" WHERE id=$1 RETURNING id", key, name)
	if _, repeated := s.db.UniqueViolation(err); repeated {
		return workloads.ErrNameInUse
	}

	return err
}

// ReadWorkerKey returns a worker's lasting key, also of a removed one. It fails
// with [workloads.ErrWorkerNotFound] without a row.
func (s *Store) ReadWorkerKey(ctx context.Context, workerID string) ([]byte, bool, error) {
	key, err := s.db.ID("worker", workerID)
	if err != nil {
		return nil, false, workloads.ErrWorkerNotFound
	}

	var (
		lasting []byte
		removed database.Time
	)

	err = s.scan(ctx, []any{&lasting, &removed},
		"SELECT lasting_public_key, removed_at FROM workers WHERE id=$1", key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, workloads.ErrWorkerNotFound
	}

	if err != nil {
		return nil, false, fmt.Errorf("read the worker's key: %w", err)
	}

	return lasting, !removed.IsZero(), nil
}
