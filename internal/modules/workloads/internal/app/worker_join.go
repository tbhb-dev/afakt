// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"crypto"
	"crypto/x509"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// Join uses a token up for one worker, in one transaction: a new one, or the one
// that nobody has removed and that has this lasting key. The same token and key
// get the same worker again until the token ends. It fails with
// [workloads.ErrWorkerTokenRefused], a [workloads.WorkerTokenUsedError],
// [workloads.ErrNameInUse], or [workloads.ErrRemoved] for a repeat after the
// worker's removal. A failed join leaves the token as it was.
func (j *Joins) Join(ctx context.Context, join workloads.Join) (workloads.WorkerRecord, error) {
	var worker workloads.WorkerRecord

	// One form for each key, so that the same key is always the same bytes.
	key, err := x509.MarshalPKIXPublicKey(join.LastingKey)
	if err == nil {
		err = j.store.InTx(ctx, func(ctx context.Context) error {
			worker, err = j.joinLocked(ctx, join, key)

			return err
		})
	}

	if err != nil {
		return workloads.WorkerRecord{}, fmt.Errorf("join worker: %w", err)
	}

	return worker, nil
}

func (j *Joins) joinLocked(
	ctx context.Context, join workloads.Join, key []byte,
) (workloads.WorkerRecord, error) {
	var none workloads.WorkerRecord

	// Every other join with this token waits here.
	token, err := j.store.LockWorkerToken(ctx, join.TokenID)
	if errors.Is(err, workloads.ErrWorkerTokenNotFound) {
		return none, fmt.Errorf("%w: there's no such token", workloads.ErrWorkerTokenRefused)
	}

	if err != nil {
		return none, err
	}

	// After the lock, so that a join that waited for it can't pass the end.
	now := j.now()

	repeat, err := JudgeJoin(token, key, now)
	if err != nil {
		return none, err
	}

	if !repeat {
		token.UsedAt, token.LastingKey = now, key

		token.WorkerID, err = j.enroll(ctx, join, key, now)
		if err == nil {
			err = j.store.UseWorkerToken(ctx, token)
		}

		if err != nil {
			return none, err
		}
	}

	worker, err := j.store.ReadWorker(ctx, token.WorkerID)
	// A removed worker needs a new token, so its old one gives nothing.
	if errors.Is(err, workloads.ErrWorkerNotFound) {
		return none, workloads.ErrRemoved
	}

	return worker, err
}

// enroll returns the ID of the worker with this lasting key, under its new name.
// Without one, it writes a worker that has a new ID.
func (j *Joins) enroll(
	ctx context.Context, join workloads.Join, key []byte, now time.Time,
) (string, error) {
	workerID, err := j.store.LockWorkerByKey(ctx, key)
	if errors.Is(err, workloads.ErrWorkerNotFound) {
		var report workloads.Report

		report.ID = typeid.New("worker", now, idbytes.New())
		report.Name, report.Version = join.Name, join.Version
		report.OS, report.Architecture, report.Hypervisor = join.OS, join.Architecture, join.Hypervisor
		// No room and not ready, until its first report says otherwise.
		report.NotReadyReason = workloads.NoReports

		var added bool

		added, err = j.store.AddJoinedWorker(ctx, report, key, now)
		if err != nil || added {
			return report.ID, err
		}

		// Another join has written this key, or another worker has the name.
		workerID, err = j.store.LockWorkerByKey(ctx, key)
		if errors.Is(err, workloads.ErrWorkerNotFound) {
			return "", workloads.ErrNameInUse
		}
	}

	if err != nil {
		return "", err
	}

	return workerID, j.store.RenameWorker(ctx, workerID, join.Name)
}

// Key returns the lasting key of a worker that nobody has removed, for a renewal.
// It fails with [workloads.ErrRemoved] or [workloads.ErrWorkerNotFound], the
// latter also for a worker that hasn't joined.
func (j *Joins) Key(ctx context.Context, workerID string) (crypto.PublicKey, error) {
	var key crypto.PublicKey

	der, removed, err := j.store.ReadWorkerKey(ctx, workerID)

	switch {
	case err != nil:
	case removed:
		err = workloads.ErrRemoved
	case len(der) == 0:
		err = fmt.Errorf("%w: it has no lasting key", workloads.ErrWorkerNotFound)
	default:
		key, err = x509.ParsePKIXPublicKey(der)
	}

	if err != nil {
		return nil, fmt.Errorf("read the lasting key: %w", err)
	}

	return key, nil
}

// JudgeJoin says what a join with this lasting key gets from a token at now. It's
// a repeat if the token was used with the same key, so that the join gets the
// same worker again, because an answer may have been lost.
func JudgeJoin(token workloads.WorkerToken, key []byte, now time.Time) (bool, error) {
	use := identity.JudgeTokenUse(identity.OneTimeToken{
		ExpiresAt: token.ExpiresAt,
		UsedAt:    token.UsedAt,
		UsedBy:    token.LastingKey,
	}, key, now)

	if use == identity.TokenUsedByOther {
		return false, &workloads.WorkerTokenUsedError{TokenID: token.ID}
	}

	if use == identity.TokenEnded {
		return false, fmt.Errorf("%w: it has ended", workloads.ErrWorkerTokenRefused)
	}

	return use == identity.TokenRepeat, nil
}
