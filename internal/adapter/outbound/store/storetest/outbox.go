// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// OutboxStore is the contract for transactional event delivery.
type OutboxStore interface {
	WithOutbox(
		ctx context.Context, message workload.OutboxMessage, change func(records.OutboxTx) error,
	) error
	ClaimOutbox(ctx context.Context, limit int) ([]workload.OutboxClaim, error)
	FinishOutbox(ctx context.Context, claim workload.OutboxClaim) error
}

const allClaims, written, publishers, lapse = 10, 3, 2, "-61 seconds"

// Outbox checks the shared transaction, competing claims and lapsed claims.
// The database reaches the same tables as the two stores.
func Outbox(t *testing.T, store, writer OutboxStore, database *sql.DB, postgres bool) {
	t.Helper()

	ctx, messages := t.Context(), writeOutbox(t, store)
	age := func(shift string) { must(t, ageOutbox(ctx, database, postgres, shift)) }

	if postgres {
		transaction, err := database.BeginTx(ctx, nil)
		must(t, err)
		_, err = transaction.ExecContext(ctx, "SELECT id FROM outbox_messages LIMIT 1 FOR UPDATE")
		must(t, err)
		claimOutbox(t, writer, allClaims, written-1)
		must(t, transaction.Rollback())
		age(lapse)
	}

	_, zero := store.ClaimOutbox(ctx, 0)

	_, negative := store.ClaimOutbox(ctx, -1)
	if zero == nil || negative == nil {
		t.Fatal("claimed without a positive limit")
	}

	raceForOutbox(t, store, writer, age)

	old := claimOutbox(t, store, allClaims, written)

	age("-30 seconds")
	claimOutbox(t, writer, allClaims, 0)
	age("-31 seconds")
	must(t, renewToken(ctx, database, &old[0]))
	checkClaimLost(t, store, old[0]) // It lapsed, though nobody has taken it yet.

	live := claimOutbox(t, writer, allClaims, written)
	checkClaimLost(t, store, old[0])

	// A publisher whose clock is an hour ahead can't put its time in a claim.
	live[0].Token = time.Now().Add(time.Hour).UTC().Format("2006-01-02T15:04:05.000000Z")
	checkClaimLost(t, store, live[0])
	age(lapse)

	// The first message always fails, and the others still get through.
	for range written {
		next := claimOutbox(t, store, 1, 1)[0]
		if next.ID != messages[0].ID {
			must(t, store.FinishOutbox(ctx, next))
			checkClaimLost(t, store, next)
		}

		age(lapse)
	}

	left := claimOutbox(t, store, allClaims, 1)
	if left[0].OutboxMessage != messages[0] {
		t.Fatalf("left %+v", left)
	}
}

// ageOutbox moves the times back, as if that much database time had passed.
func ageOutbox(ctx context.Context, database *sql.DB, postgres bool, shift string) error {
	query := `UPDATE outbox_messages SET
		created_at=strftime('%Y-%m-%dT%H:%M:%S', created_at, $1) || substr(created_at, 20),
		updated_at=strftime('%Y-%m-%dT%H:%M:%S', updated_at, $1) || substr(updated_at, 20)`
	if postgres {
		query = `UPDATE outbox_messages SET
			created_at=created_at+CAST($1 AS interval), updated_at=updated_at+CAST($1 AS interval)`
	}

	_, err := database.ExecContext(ctx, query, shift)

	return errors.Join(err)
}

// renewToken gives a claim the token that it would have after ageOutbox, which
// moves the time that the token stands for.
func renewToken(ctx context.Context, database *sql.DB, claim *workload.OutboxClaim) error {
	const query = "SELECT CAST(updated_at AS text) FROM outbox_messages WHERE subject=$1"

	return errors.Join(database.QueryRowContext(ctx, query, claim.Subject).Scan(&claim.Token))
}

func raceForOutbox(t *testing.T, store, writer OutboxStore, age func(string)) {
	t.Helper()

	for range 50 {
		var ready sync.WaitGroup

		ready.Add(publishers)

		results := make(chan []workload.OutboxClaim)

		for _, competitor := range []OutboxStore{store, writer} {
			go func() {
				ready.Done()
				ready.Wait()

				claims, err := competitor.ClaimOutbox(t.Context(), 1)
				if err != nil {
					t.Error(err)
				}

				results <- claims
			}()
		}

		claims := slices.Concat(<-results, <-results)
		if len(claims) != publishers || claims[0].ID == claims[1].ID {
			t.Fatalf("competing claims: %+v", claims)
		}

		age(lapse)
	}
}

func claimOutbox(t *testing.T, store OutboxStore, limit, want int) []workload.OutboxClaim {
	t.Helper()

	claims, err := store.ClaimOutbox(t.Context(), limit)
	must(t, err)

	if len(claims) != want {
		t.Fatalf("claimed %+v, want %d messages", claims, want)
	}

	held := make([]workload.OutboxClaim, want)
	copy(held, claims)

	return held
}

func checkClaimLost(t *testing.T, store OutboxStore, claim workload.OutboxClaim) {
	t.Helper()

	err := store.FinishOutbox(t.Context(), claim)
	if !errors.Is(err, workload.ErrOutboxClaimLost) {
		t.Fatalf("marked %+v without a live claim: %v", claim, err)
	}
}

// writeOutbox commits some messages after checking that failed writes leave none.
func writeOutbox(t *testing.T, store OutboxStore) []workload.OutboxMessage {
	t.Helper()

	ctx := t.Context()
	messages := make([]workload.OutboxMessage, 0, written)

	for index := range written {
		var spec workload.WorkloadSpec

		resource := workload.Resource{
			Workload:  workload.NewWorkload(workload.NewID(time.Now(), idbytes.New()), "", spec, 1),
			ProjectID: defaultProject,
			Type:      "empty", Revision: 1,
		}
		message := workload.OutboxMessage{
			ID:            typeid.New("outbox_message", time.Unix(int64(index), 0), idbytes.New()),
			Subject:       "afakt.events." + resource.ProjectID + ".workload." + resource.Workload.ID,
			EventDocument: `{"revision": 1}`,
		}
		insert := func(writes records.OutboxTx) error { return writes.InsertWorkload(ctx, resource) }

		err := store.WithOutbox(ctx, message, func(writes records.OutboxTx) error {
			must(t, insert(writes))

			owner := resource.Workload.Owner()
			owner.Generation++

			return writes.UpdateWorkloadState(
				ctx, owner, workload.WorkloadProvisioning, workload.Created, owner.Generation,
			)
		})
		if !errors.Is(err, workload.ErrStaleGeneration) {
			t.Fatalf("stale change: %v", err)
		}

		invalid := message
		invalid.Subject = "*"

		if store.WithOutbox(ctx, invalid, insert) == nil {
			t.Fatal("invalid message committed")
		}

		must(t, store.WithOutbox(ctx, message, insert))
		messages = append(messages, message)
	}

	return messages
}
