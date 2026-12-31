// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/actions"
)

// AuditedJoins is [Joins] for a server: each change and its audit record are one
// transaction, so without the record neither happens.
type AuditedJoins struct {
	joins *Joins
	log   audit.Logger
}

// NewAuditedJoins takes the time from now and logs to log.
func NewAuditedJoins(store JoinStore, now func() time.Time, log audit.Logger) *AuditedJoins {
	return &AuditedJoins{joins: NewJoins(store, now), log: log}
}

// Join is [Joins.Join] for a caller at this network address. A join that finds the
// worker it created before has a record too.
func (a *AuditedJoins) Join(
	ctx context.Context, join workloads.Join, address string,
) (workloads.WorkerRecord, error) {
	var worker workloads.WorkerRecord

	key, err := x509.MarshalPKIXPublicKey(join.LastingKey)
	if err == nil {
		err = a.joins.store.InTx(ctx, func(ctx context.Context) error {
			worker, err = a.joins.Join(ctx, join)
			if err != nil {
				return err
			}

			var record audit.Record

			sum := sha256.Sum256(key)
			record.Action, record.Address = actions.Joined(), address
			record.WorkerID, record.WorkerTokenID = worker.ID, join.TokenID
			record.Name, record.KeySHA256 = worker.Name, hex.EncodeToString(sum[:])

			return a.log.Log(ctx, record)
		})
	}

	if err != nil {
		return workloads.WorkerRecord{}, fmt.Errorf("record the join: %w", err)
	}

	return worker, nil
}

// CreateToken is [Joins.CreateToken] on behalf of actor.
func (a *AuditedJoins) CreateToken(
	ctx context.Context, actor string,
) (workloads.WorkerToken, error) {
	var token workloads.WorkerToken

	err := a.joins.store.InTx(ctx, func(ctx context.Context) error {
		var err error

		token, err = a.joins.CreateToken(ctx)
		if err != nil {
			return err
		}

		return a.log.Log(ctx, tokenRecord(actions.TokenCreated(), token.ID, actor))
	})
	if err != nil {
		return workloads.WorkerToken{}, fmt.Errorf("record the new token: %w", err)
	}

	return token, nil
}

// ListTokens is [Joins.ListTokens].
func (a *AuditedJoins) ListTokens(ctx context.Context) ([]workloads.WorkerToken, error) {
	return a.joins.ListTokens(ctx)
}

// DeleteToken is [Joins.DeleteToken] on behalf of actor.
func (a *AuditedJoins) DeleteToken(ctx context.Context, actor, tokenID string) error {
	err := a.joins.store.InTx(ctx, func(ctx context.Context) error {
		err := a.joins.DeleteToken(ctx, tokenID)
		if err != nil {
			return err
		}

		return a.log.Log(ctx, tokenRecord(actions.TokenDeleted(), tokenID, actor))
	})
	if err != nil {
		return fmt.Errorf("record the end of the token: %w", err)
	}

	return nil
}

func tokenRecord(action audit.Action, tokenID, actor string) audit.Record {
	var record audit.Record

	record.Action, record.WorkerTokenID, record.Actor = action, tokenID, actor

	return record
}

// Worker returns the worker with this ID, for a caller that has proven to be it. It
// fails with [workloads.ErrRemoved] or [workloads.ErrWorkerNotFound].
func (a *AuditedJoins) Worker(
	ctx context.Context, workerID string,
) (workloads.WorkerRecord, error) {
	var none workloads.WorkerRecord

	_, removed, err := a.joins.store.ReadWorkerKey(ctx, workerID)

	switch {
	case err != nil:
		return none, fmt.Errorf("read the worker: %w", err)
	case removed:
		return none, workloads.ErrRemoved
	}

	worker, err := a.joins.store.ReadWorker(ctx, workerID)
	if err != nil {
		return none, fmt.Errorf("read the worker: %w", err)
	}

	return worker, nil
}

// StoredKey returns the lasting public key of a worker in PKIX form, also of a removed
// one. A caller checks a signature with it before it says anything about the worker,
// so that only the key's owner learns that somebody removed it. It fails with
// [workloads.ErrWorkerNotFound] for a worker that has no key.
func (a *AuditedJoins) StoredKey(ctx context.Context, workerID string) ([]byte, error) {
	key, _, err := a.joins.store.ReadWorkerKey(ctx, workerID)
	if err == nil && len(key) == 0 {
		err = fmt.Errorf("%w: it has no lasting key", workloads.ErrWorkerNotFound)
	}

	if err != nil {
		return nil, fmt.Errorf("read the lasting key: %w", err)
	}

	return key, nil
}
