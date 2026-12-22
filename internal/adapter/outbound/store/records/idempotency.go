// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	idempotencyLease = time.Minute
	idempotencyTTL   = 24 * time.Hour
)

// ClaimIdempotency reserves a request by key and digest. An expired claim can
// be taken over by the same request. Completed requests return the first reply.
func (s Store) ClaimIdempotency(
	ctx context.Context,
	key, digest string,
	now time.Time,
) (port.IdempotencyClaim, error) {
	now = now.UTC().Truncate(time.Microsecond)
	claim := port.IdempotencyClaim{
		ID: newID("idempotency_key"), Key: key, RequestSHA256: digest,
		LockedUntil: now.Add(idempotencyLease),
		Completed:   false, ResponseStatus: 0, ResponseDocument: "",
	}

	err := s.transaction(ctx, func(store Store) error {
		identifier, err := store.databaseID("idempotency_key", claim.ID)
		if err != nil {
			return err
		}

		query := `INSERT INTO idempotency_keys (id,key,request_sha256,state,locked_until,expires_at,created_at,updated_at)
			VALUES ($1,$2,$3,'in-flight',$4,$5,$6,$6)
			ON CONFLICT (key) DO UPDATE SET locked_until=excluded.locked_until, updated_at=` + store.now() + `
			WHERE idempotency_keys.request_sha256=excluded.request_sha256 AND idempotency_keys.state='in-flight'
			AND idempotency_keys.locked_until<=$6 RETURNING id`

		err = store.tx.QueryRowContext(
			ctx,
			query,
			identifier,
			key,
			digest,
			store.boundTime(
				claim.LockedUntil,
			),
			store.boundTime(now.Add(idempotencyTTL)),
			store.boundTime(now),
		).Scan(&identifier)
		if errors.Is(err, sql.ErrNoRows) {
			claim, err = store.replay(ctx, key, digest)

			return err
		}

		if err != nil {
			return fmt.Errorf("claim idempotency key: %w", err)
		}

		claim.ID, err = store.publicID("idempotency_key", identifier)

		return err
	})

	return claim, err
}

func (s Store) replay(ctx context.Context, key, digest string) (port.IdempotencyClaim, error) {
	var (
		claim             port.IdempotencyClaim
		identifier, state string
		status            sql.NullInt32
		document          sql.NullString
	)

	const query = `SELECT id,request_sha256,state,response_status,response_document FROM idempotency_keys WHERE key=$1`

	err := s.tx.QueryRowContext(ctx, query, key).
		Scan(&identifier, &claim.RequestSHA256, &state, &status, &document)
	if err != nil {
		return claim, fmt.Errorf("read idempotency key: %w", err)
	}

	if claim.RequestSHA256 != digest {
		return claim, port.ErrIdempotencyKeyReused
	}

	if state != "completed" {
		return claim, port.ErrIdempotencyInFlight
	}

	claim.ID, err = s.publicID("idempotency_key", identifier)
	claim.Key, claim.Completed = key, true
	claim.ResponseStatus, claim.ResponseDocument = int(status.Int32), document.String

	return claim, err
}

// RenewIdempotency extends a live claim and returns its new fence.
func (s Store) RenewIdempotency(
	ctx context.Context,
	claim port.IdempotencyClaim,
	now time.Time,
) (port.IdempotencyClaim, error) {
	now = now.UTC().Truncate(time.Microsecond)

	next := now.Add(idempotencyLease)
	if !next.After(claim.LockedUntil) || !now.Before(claim.LockedUntil) {
		return claim, port.ErrIdempotencyClaimLost
	}

	identifier, err := s.databaseID("idempotency_key", claim.ID)
	if err != nil {
		return claim, err
	}

	query := `UPDATE idempotency_keys SET locked_until=$1, updated_at=` + s.now() + `
		WHERE id=$2 AND key=$3 AND request_sha256=$4 AND state='in-flight' AND locked_until=$5 RETURNING id`

	err = s.connection().
		QueryRowContext(ctx, query, s.boundTime(next), identifier, claim.Key, claim.RequestSHA256,
			s.boundTime(claim.LockedUntil)).
		Scan(&identifier)
	if errors.Is(err, sql.ErrNoRows) {
		return claim, port.ErrIdempotencyClaimLost
	}

	if err != nil {
		return claim, fmt.Errorf("renew idempotency claim: %w", err)
	}

	claim.LockedUntil = next

	return claim, nil
}

// FinishIdempotency stores the response only while the request still holds
// the same claim. A takeover changes the lock timestamp and fences old writers.
func (s Store) FinishIdempotency(
	ctx context.Context,
	claim port.IdempotencyClaim,
	status int,
	document string,
) error {
	identifier, err := s.databaseID("idempotency_key", claim.ID)
	if err != nil {
		return err
	}

	query := `UPDATE idempotency_keys SET state='completed', locked_until=NULL, response_status=$1,
		response_document=$2, updated_at=` + s.now() + ` WHERE id=$3 AND key=$4 AND request_sha256=$5
		AND state='in-flight' AND locked_until=$6 RETURNING id`

	err = s.connection().
		QueryRowContext(ctx, query, status, document, identifier, claim.Key, claim.RequestSHA256,
			s.boundTime(claim.LockedUntil)).
		Scan(&identifier)
	if errors.Is(err, sql.ErrNoRows) {
		return port.ErrIdempotencyClaimLost
	}

	return errors.Join(err)
}

func (s Store) boundTime(value time.Time) any {
	if s.postgres {
		return value.UTC()
	}

	return value.UTC().Format("2006-01-02T15:04:05.000000Z")
}
