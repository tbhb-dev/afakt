// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// WorkerTokenStore holds the records of worker tokens.
type WorkerTokenStore interface {
	Transactor

	CreateWorkerToken(ctx context.Context, token workloads.WorkerToken) error
	// ListWorkerTokens returns every token, the oldest first.
	ListWorkerTokens(ctx context.Context) ([]workloads.WorkerToken, error)
	// LockWorkerToken locks a token inside InTx. It fails with
	// [workloads.ErrWorkerTokenNotFound].
	LockWorkerToken(ctx context.Context, tokenID string) (workloads.WorkerToken, error)
	// UseWorkerToken writes who has used a locked token that nobody had used.
	UseWorkerToken(ctx context.Context, token workloads.WorkerToken) error
	// DeleteWorkerToken deletes a locked token.
	DeleteWorkerToken(ctx context.Context, tokenID string) error
}

// JoinStore is what worker tokens, the join and renewal read and write.
type JoinStore interface {
	WorkerTokenStore

	// LockWorkerByKey locks the worker that nobody has removed and that has this
	// lasting key, and returns its ID. It fails with [workloads.ErrWorkerNotFound].
	LockWorkerByKey(ctx context.Context, key []byte) (string, error)
	// AddJoinedWorker writes a worker that has a lasting key and has sent no
	// report. added is false if another worker has the name or the key.
	AddJoinedWorker(ctx context.Context, report workloads.Report, key []byte, at time.Time) (
		added bool, err error)
	// RenameWorker fails with [workloads.ErrNameInUse].
	RenameWorker(ctx context.Context, workerID, name string) error
	// ReadWorker is that of [WorkerStore].
	ReadWorker(ctx context.Context, ref string) (workloads.WorkerRecord, error)
	// ReadWorkerKey returns the lasting key of a worker, which is empty for one
	// that has none. It fails with [workloads.ErrWorkerNotFound] without a row.
	ReadWorkerKey(ctx context.Context, workerID string) (key []byte, removed bool, err error)
}

// Joins creates worker tokens and lets workers join with them, on the server that
// holds the database lock.
type Joins struct {
	store JoinStore
	now   func() time.Time
}

// NewJoins takes the time from now.
func NewJoins(store JoinStore, now func() time.Time) *Joins {
	return &Joins{store: store, now: now}
}

// CreateToken makes a token that ends after [workloads.WorkerTokenLifetime]. The
// caller signs its join token with a [workloads.TokenSigner].
func (j *Joins) CreateToken(ctx context.Context) (workloads.WorkerToken, error) {
	var token workloads.WorkerToken

	// The databases keep microseconds, so the caller gets what they keep.
	token.CreatedAt = j.now().UTC().Truncate(time.Microsecond)
	token.ExpiresAt = token.CreatedAt.Add(workloads.WorkerTokenLifetime)

	// A version 4 ID, which nobody can guess from the time.
	identifier, err := typeid.FromUUID("worker_token", uuid.NewV4().String())
	if err == nil {
		token.ID = identifier
		err = j.store.CreateWorkerToken(ctx, token)
	}

	if err != nil {
		return workloads.WorkerToken{}, fmt.Errorf("create worker token: %w", err)
	}

	return token, nil
}

// ListTokens returns every worker token, the oldest first.
func (j *Joins) ListTokens(ctx context.Context) ([]workloads.WorkerToken, error) {
	tokens, err := j.store.ListWorkerTokens(ctx)
	if err != nil {
		return nil, fmt.Errorf("list worker tokens: %w", err)
	}

	return tokens, nil
}

// DeleteToken deletes a token that nobody has used. For a used one, it fails with
// a [workloads.WorkerTokenUsedError].
func (j *Joins) DeleteToken(ctx context.Context, tokenID string) error {
	err := j.store.InTx(ctx, func(ctx context.Context) error {
		token, err := j.store.LockWorkerToken(ctx, tokenID)

		switch {
		case err != nil:
			return err
		case !token.UsedAt.IsZero():
			return &workloads.WorkerTokenUsedError{TokenID: token.ID}
		default:
			return j.store.DeleteWorkerToken(ctx, token.ID)
		}
	})
	if err != nil {
		return fmt.Errorf("delete worker token: %w", err)
	}

	return nil
}
