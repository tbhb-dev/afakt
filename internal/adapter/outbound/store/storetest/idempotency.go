// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
)

// IdempotencyStore is the request replay contract.
type IdempotencyStore interface {
	ClaimIdempotency(
		ctx context.Context,
		key, digest string,
		now time.Time,
	) (port.IdempotencyClaim, error)
	FinishIdempotency(
		ctx context.Context,
		claim port.IdempotencyClaim,
		status int,
		document string,
	) error
	RenewIdempotency(
		ctx context.Context,
		claim port.IdempotencyClaim,
		now time.Time,
	) (port.IdempotencyClaim, error)
}

// Idempotency checks racing requests, response replay and fencing after takeover.
func Idempotency(t *testing.T, store, writer IdempotencyStore) {
	t.Helper()

	ctx := t.Context()
	now := time.Now()
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte("request")))
	other := fmt.Sprintf("%x", sha256.Sum256([]byte("different")))
	claim := competeForKey(t, store, writer, digest, now)

	const (
		status   = 201
		response = `{"body": "created"}`
	)

	must(t, store.FinishIdempotency(ctx, claim, status, response))
	replay, err := writer.ClaimIdempotency(ctx, claim.Key, digest, now)
	must(t, err)

	if !replay.Completed || replay.ID != claim.ID || replay.ResponseStatus != status ||
		replay.ResponseDocument != response {
		t.Fatalf("incorrect replay: %+v", replay)
	}

	_, err = writer.ClaimIdempotency(ctx, claim.Key, other, now)
	if !errors.Is(err, port.ErrIdempotencyKeyReused) {
		t.Fatalf("different request reused key: %v", err)
	}

	checkTakeover(t, store, writer, digest, now)
	checkRenewal(t, store, writer, digest, now)
}

func competeForKey(
	t *testing.T,
	store, writer IdempotencyStore,
	digest string,
	now time.Time,
) port.IdempotencyClaim {
	t.Helper()

	start := make(chan struct{})

	type result struct {
		claim port.IdempotencyClaim
		err   error
	}

	const competitors = 2

	results := make(chan result, competitors)

	for _, competitor := range []IdempotencyStore{store, writer} {
		go func() {
			<-start

			claim, err := competitor.ClaimIdempotency(t.Context(), "create", digest, now)
			results <- result{claim, err}
		}()
	}

	close(start)

	first, second := <-results, <-results
	if first.err == nil {
		first, second = second, first
	}

	if second.err != nil || !errors.Is(first.err, port.ErrIdempotencyInFlight) ||
		second.claim.Completed {
		t.Fatalf("competing requests: %+v, %+v", first, second)
	}

	return second.claim
}

func checkTakeover(t *testing.T, store, writer IdempotencyStore, digest string, now time.Time) {
	t.Helper()

	ctx := t.Context()
	old, err := store.ClaimIdempotency(ctx, "retry", digest, now)
	must(t, err)
	current, err := writer.ClaimIdempotency(ctx, old.Key, digest, old.LockedUntil.Add(time.Second))
	must(t, err)

	if current.ID != old.ID || !current.LockedUntil.After(old.LockedUntil) {
		t.Fatalf("invalid takeover: %+v", current)
	}

	err = store.FinishIdempotency(ctx, old, http.StatusOK, `{}`)
	if !errors.Is(err, port.ErrIdempotencyClaimLost) {
		t.Fatalf("expired owner finished the request: %v", err)
	}

	must(t, writer.FinishIdempotency(ctx, current, http.StatusOK, `{}`))
}

func checkRenewal(t *testing.T, store, writer IdempotencyStore, digest string, now time.Time) {
	t.Helper()

	ctx := t.Context()
	old, err := store.ClaimIdempotency(ctx, "renew", digest, now)
	must(t, err)

	const leaseAdvance = 30 * time.Second

	renewed, err := store.RenewIdempotency(ctx, old, now.Add(leaseAdvance))
	must(t, err)

	if renewed.ID != old.ID || !renewed.LockedUntil.After(old.LockedUntil) {
		t.Fatalf("invalid renewal: %+v", renewed)
	}

	_, err = writer.ClaimIdempotency(ctx, old.Key, digest, old.LockedUntil)
	if !errors.Is(err, port.ErrIdempotencyInFlight) {
		t.Fatalf("renewed claim was stolen: %v", err)
	}

	err = store.FinishIdempotency(ctx, old, http.StatusOK, `{}`)
	if !errors.Is(err, port.ErrIdempotencyClaimLost) {
		t.Fatalf("old fence finished the request: %v", err)
	}

	must(t, store.FinishIdempotency(ctx, renewed, http.StatusOK, `{}`))
}
