// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/database"
)

const workerTokenQuery = `SELECT id, created_at, expires_at, used_at, worker_id, lasting_public_key
	FROM worker_tokens`

// CreateWorkerToken writes a token that nobody has used.
func (s *Store) CreateWorkerToken(ctx context.Context, token workloads.WorkerToken) error {
	key, err := s.db.ID("worker_token", token.ID)
	if err != nil {
		return err
	}

	created := s.db.TimeValue(token.CreatedAt)

	err = s.exec(ctx, `INSERT INTO worker_tokens (id, created_at, updated_at, expires_at)
		VALUES ($1, $2, $2, $3)`, key, created, s.db.TimeValue(token.ExpiresAt))
	if err != nil {
		return fmt.Errorf("add the worker token: %w", err)
	}

	return nil
}

// ListWorkerTokens returns every token, the oldest first.
func (s *Store) ListWorkerTokens(ctx context.Context) ([]workloads.WorkerToken, error) {
	var found []workloads.WorkerToken

	err := s.each(ctx, func(rows *sql.Rows) error {
		token, err := s.scanWorkerToken(rows.Scan)
		found = append(found, token)

		return err
	}, workerTokenQuery+" ORDER BY created_at, id")
	if err != nil {
		return nil, fmt.Errorf("list the worker tokens: %w", err)
	}

	return found, nil
}

// LockWorkerToken locks a token's row. It fails with
// [workloads.ErrWorkerTokenNotFound], also for an ID of another form.
func (s *Store) LockWorkerToken(
	ctx context.Context, tokenID string,
) (workloads.WorkerToken, error) {
	var none workloads.WorkerToken

	key, err := s.db.ID("worker_token", tokenID)
	if err != nil {
		return none, workloads.ErrWorkerTokenNotFound
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return none, fmt.Errorf("reach the database: %w", err)
	}

	row := querier.QueryRowContext(ctx, workerTokenQuery+" WHERE id=$1"+s.db.ForUpdate(), key)

	token, err := s.scanWorkerToken(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return none, workloads.ErrWorkerTokenNotFound
	}

	return token, err
}

func (s *Store) scanWorkerToken(scan func(...any) error) (workloads.WorkerToken, error) {
	var (
		token                  workloads.WorkerToken
		key                    string
		worker                 sql.NullString
		created, expires, used database.Time
	)

	err := scan(&key, &created, &expires, &used, &worker, &token.LastingKey)
	if err != nil {
		return token, fmt.Errorf("read a worker token: %w", err)
	}

	var keyErr, workerErr error

	token.ID, keyErr = s.db.PublicID("worker_token", key)
	token.CreatedAt, token.ExpiresAt, token.UsedAt = created.Time, expires.Time, used.Time

	if worker.Valid {
		token.WorkerID, workerErr = s.db.PublicID("worker", worker.String)
	}

	return token, errors.Join(keyErr, workerErr)
}

// UseWorkerToken writes when, with which key and for which worker a token was
// used. One statement checks that nobody has, and writes.
func (s *Store) UseWorkerToken(ctx context.Context, token workloads.WorkerToken) error {
	key, err := s.db.ID("worker_token", token.ID)
	if err != nil {
		return err
	}

	worker, err := s.db.ID("worker", token.WorkerID)
	if err != nil {
		return err
	}

	return s.writeOne(ctx, workloads.ErrWorkerTokenUsed,
		"UPDATE worker_tokens SET used_at=$2, worker_id=$3, lasting_public_key=$4, updated_at="+
			s.db.Now()+" WHERE id=$1 AND used_at IS NULL RETURNING id",
		key, s.db.TimeValue(token.UsedAt), worker, token.LastingKey)
}

// DeleteWorkerToken deletes a locked token.
func (s *Store) DeleteWorkerToken(ctx context.Context, tokenID string) error {
	key, err := s.db.ID("worker_token", tokenID)
	if err != nil {
		return err
	}

	err = s.exec(ctx, "DELETE FROM worker_tokens WHERE id=$1", key)
	if err != nil {
		return fmt.Errorf("delete the worker token: %w", err)
	}

	return nil
}
