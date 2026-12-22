// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// OutboxStore is the contract for transactional event delivery.
type OutboxStore interface {
	WorkloadStore
	WithOutbox(
		ctx context.Context, message port.OutboxMessage, change func(port.OutboxTx) error,
	) error
	ClaimOutbox(ctx context.Context, now time.Time, limit int) ([]port.OutboxClaim, error)
	FinishOutbox(ctx context.Context, claim port.OutboxClaim, now time.Time) error
}

const (
	allClaims = 10
	lockWait  = allClaims * time.Second
	written   = 2
	lockRow   = "SELECT id FROM outbox_messages WHERE id=$1 FOR UPDATE"
)

// Outbox checks the shared transaction, competing claims and lapsed claims.
// The database reaches the same tables as the two stores.
func Outbox(t *testing.T, store, writer OutboxStore, database *sql.DB, postgres bool) {
	t.Helper()

	ctx, messages, now := t.Context(), writeOutbox(t, store), time.Now()

	if postgres {
		checkLockedClaim(t, writer, database, messages, now)
		now = now.Add(time.Hour) // Lapse that claim.
	}

	claims := competeForOutbox(t, store, writer, now)
	if !slices.Equal(claimedMessages(claims), messages) {
		t.Fatalf("claimed %+v, want each of %+v once", claims, messages)
	}

	early, err := writer.ClaimOutbox(ctx, now.Add(time.Minute-time.Second), allClaims)
	must(t, err)

	later := now.Add(time.Minute)
	again, err := writer.ClaimOutbox(ctx, later, allClaims)
	must(t, err)

	if len(early) != 0 || !slices.Equal(claimedMessages(again), messages) {
		t.Fatalf("lapsed claims: early %+v, later %+v", early, again)
	}

	for _, claim := range claims {
		err = store.FinishOutbox(ctx, claim, later)
		if !errors.Is(err, port.ErrOutboxClaimLost) {
			t.Fatalf("stale publisher marked the message: %v", err)
		}
	}

	for _, claim := range again {
		must(t, writer.FinishOutbox(ctx, claim, later))

		err = writer.FinishOutbox(ctx, claim, later)
		if !errors.Is(err, port.ErrOutboxClaimLost) {
			t.Fatalf("published twice: %v", err)
		}
	}

	left, err := store.ClaimOutbox(ctx, later.Add(time.Hour), allClaims)
	must(t, err)

	if len(left) != 0 {
		t.Fatalf("published messages claimed again: %+v", left)
	}
}

// writeOutbox commits two messages after checking that failed writes leave none.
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

			return writes.UpdateWorkloadState(
				ctx, owner, workload.WorkloadProvisioning, workload.Created, owner.Generation,
			)
		})
		if !errors.Is(err, workload.ErrStaleGeneration) {
			t.Fatalf("stale change: %v", err)
		}

		invalid := message
		invalid.Subject = "*"

		err = store.WithOutbox(ctx, invalid, insert)
		if err == nil {
			t.Fatal("invalid message committed")
		}

		// The insert succeeds only if both failures rolled it back.
		must(t, store.WithOutbox(ctx, message, insert))
		messages = append(messages, message)
	}

	return messages
}

// checkLockedClaim holds the first row as an uncommitted claim would.
func checkLockedClaim(
	t *testing.T, store OutboxStore, database *sql.DB, messages []port.OutboxMessage, now time.Time,
) {
	t.Helper()

	transaction, err := database.BeginTx(t.Context(), nil)
	must(t, err)

	defer func() { must(t, transaction.Rollback()) }()

	key, err := typeid.UUID("outbox_message", messages[0].ID)
	must(t, err)
	_, err = transaction.ExecContext(t.Context(), lockRow, key)
	must(t, err)

	// A claim that waits for the lock hits this deadline.
	ctx, cancel := context.WithTimeout(t.Context(), lockWait)
	defer cancel()

	claims, err := store.ClaimOutbox(ctx, now, allClaims)
	must(t, err)

	if !slices.Equal(claimedMessages(claims), messages[1:]) {
		t.Fatalf("claim beside a locked row: %+v", claims)
	}
}

func competeForOutbox(t *testing.T, store, writer OutboxStore, now time.Time) []port.OutboxClaim {
	t.Helper()

	start := make(chan struct{})
	results := make(chan []port.OutboxClaim, written)

	for _, competitor := range []OutboxStore{store, writer} {
		go func() {
			<-start

			claims, err := competitor.ClaimOutbox(t.Context(), now, 1)
			if err != nil {
				t.Error(err)
			}

			results <- claims
		}()
	}

	close(start)

	claims := slices.Concat(<-results, <-results)
	slices.SortFunc(claims, func(a, b port.OutboxClaim) int { return cmp.Compare(a.ID, b.ID) })

	return claims
}

func claimedMessages(claims []port.OutboxClaim) []port.OutboxMessage {
	messages := make([]port.OutboxMessage, 0, len(claims))
	for _, claim := range claims {
		messages = append(messages, claim.OutboxMessage)
	}

	return messages
}
