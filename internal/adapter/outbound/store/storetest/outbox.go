// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// OutboxStore is the contract for transactional event delivery.
type OutboxStore interface {
	WithOutbox(ctx context.Context, message port.OutboxMessage, change func(port.OutboxTx) error) error
	ClaimOutbox(ctx context.Context, limit int) ([]port.OutboxClaim, error)
	FinishOutbox(ctx context.Context, claim port.OutboxClaim) error
}

const (
	allClaims = 10
	written   = 3
	races     = 50
	lapse     = "-61 seconds"
)

// Outbox checks the shared transaction, competing claims and lapsed claims.
// The database reaches the same tables as the two stores.
func Outbox(t *testing.T, store, writer OutboxStore, database *sql.DB, postgres bool) {
	t.Helper()

	ctx, messages := t.Context(), writeOutbox(t, store)
	// age moves the rows back, as if that much database time had passed.
	age := func(by string) {
		moved := "strftime('%%Y-%%m-%%dT%%H:%%M:%%S', %[1]s, $1) || substr(%[1]s, 20)"
		if postgres {
			moved = "%[1]s+CAST($1 AS interval)"
		}

		query := "UPDATE outbox_messages SET created_at=" + fmt.Sprintf(moved, "created_at") +
			", updated_at=" + fmt.Sprintf(moved, "updated_at")
		_, err := database.ExecContext(ctx, query, by)
		must(t, err)
	}
	claim := func(limit, want int) []port.OutboxClaim {
		claims, err := writer.ClaimOutbox(ctx, limit)
		must(t, err)

		if len(claims) != want {
			t.Fatalf("claimed %+v, want %d messages", claims, want)
		}

		return claims
	}
	lost := func(claim port.OutboxClaim) {
		err := store.FinishOutbox(ctx, claim)
		if !errors.Is(err, port.ErrOutboxClaimLost) {
			t.Fatalf("marked %+v without a live claim: %v", claim, err)
		}
	}

	if postgres {
		// Hold the first row as an uncommitted claim would. A claim skips it.
		transaction, err := database.BeginTx(ctx, nil)
		must(t, err)
		key, err := typeid.UUID("outbox_message", messages[0].ID)
		must(t, err)
		_, err = transaction.ExecContext(ctx, "SELECT id FROM outbox_messages WHERE id=$1 FOR UPDATE", key)
		must(t, err)
		claim(allClaims, written-1)
		must(t, transaction.Rollback())
		age(lapse)
	}

	for _, limit := range []int{0, -1} {
		claims, err := store.ClaimOutbox(ctx, limit)
		if err == nil {
			t.Fatalf("limit %d claimed %+v", limit, claims)
		}
	}

	// Two publishers, released together, each get their own message.
	for range races {
		var ready sync.WaitGroup

		results := make(chan []port.OutboxClaim)

		ready.Add(2)

		for _, competitor := range []OutboxStore{store, writer} {
			go func() {
				ready.Done()
				ready.Wait()

				claims, err := competitor.ClaimOutbox(ctx, 1)
				if err != nil {
					t.Error(err)
				}

				results <- claims
			}()
		}

		claims := slices.Concat(<-results, <-results)
		if len(claims) != 2 || claims[0].ID == claims[1].ID {
			t.Fatalf("competing claims: %+v", claims)
		}

		age(lapse)
	}

	old := claim(allClaims, written)

	age("-30 seconds")
	claim(allClaims, 0)
	age("-31 seconds")
	lost(old[0]) // It lapsed, though nobody has taken it yet.

	live := claim(allClaims, written)
	lost(old[0])

	// A publisher whose clock is an hour ahead can't put its time in a claim.
	live[0].Token = time.Now().Add(time.Hour).UTC().Format("2006-01-02T15:04:05.000000Z")
	lost(live[0])
	age(lapse)

	// The first message always fails, and the others still get through.
	for range written {
		next := claim(1, 1)[0]
		if next.ID != messages[0].ID {
			must(t, store.FinishOutbox(ctx, next))
			lost(next)
		}

		age(lapse)
	}

	left := claim(allClaims, 1)
	if left[0].OutboxMessage != messages[0] {
		t.Fatalf("left %+v", left)
	}
}

// writeOutbox commits some messages after checking that failed writes leave none.
func writeOutbox(t *testing.T, store OutboxStore) []port.OutboxMessage {
	t.Helper()

	ctx := t.Context()
	messages := make([]port.OutboxMessage, 0, written)

	for index := range written {
		var spec workload.WorkloadSpec

		resource := workload.Resource{
			Workload:  workload.NewWorkload(workload.NewID(time.Now()), "", spec, 1),
			ProjectID: "project_01kc000000e008000000000001",
			Type:      "empty",
			Revision:  1,
		}
		message := port.OutboxMessage{
			ID:            typeid.New("outbox_message", time.Unix(int64(index), 0)),
			Subject:       "afakt.events." + resource.ProjectID + ".workload." + resource.Workload.ID,
			EventDocument: `{"revision": 1}`,
		}
		insert := func(writes port.OutboxTx) error { return writes.InsertWorkload(ctx, resource) }

		err := store.WithOutbox(ctx, message, func(writes port.OutboxTx) error {
			must(t, insert(writes))

			owner := resource.Workload.Owner()
			owner.Generation++

			return writes.UpdateWorkloadState(ctx, owner, workload.WorkloadProvisioning, workload.Created, owner.Generation)
		})
		if !errors.Is(err, workload.ErrStaleGeneration) {
			t.Fatalf("stale change: %v", err)
		}

		invalid := message
		invalid.Subject = "*"

		if store.WithOutbox(ctx, invalid, insert) == nil {
			t.Fatal("invalid message committed")
		}

		// The insert succeeds only if both failures rolled it back.
		must(t, store.WithOutbox(ctx, message, insert))
		messages = append(messages, message)
	}

	return messages
}
