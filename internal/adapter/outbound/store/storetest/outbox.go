// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

var (
	errAbortTransaction = errors.New("abort transaction")
	errPublishFailed    = errors.New("publish failed")
)

// OutboxStore is the contract for transactional event delivery.
type OutboxStore[S any] interface {
	WorkloadStore
	WithOutbox(ctx context.Context, message port.OutboxMessage, change func(S) error) error
	PublishOutbox(ctx context.Context, publish func(port.OutboxMessage) error) (bool, error)
}

// Outbox tests the transaction and exclusive claim across independent writers.
func Outbox[S OutboxStore[S]](t *testing.T, store, writer S) {
	t.Helper()

	ctx := t.Context()
	now := time.Now()

	var spec workload.WorkloadSpec

	resource := workload.Resource{
		Workload:  workload.NewWorkload(workload.NewID(now), "", spec, 1),
		ProjectID: typeid.New("project", now),
		Type:      "empty",
		Revision:  1,
	}
	message := port.OutboxMessage{
		ID:            typeid.New("outbox_message", now),
		Subject:       "afakt.events." + resource.ProjectID + ".workload." + resource.Workload.ID,
		EventDocument: `{"revision": 1}`,
	}

	checkOutboxRollback(t, store, resource, message)
	must(
		t,
		store.WithOutbox(
			ctx,
			message,
			func(tx S) error { return tx.InsertWorkload(ctx, resource) },
		),
	)
	checkResource(t, store, resource)
	checkOutboxClaims(t, store, writer, message)
}

func checkOutboxRollback[S OutboxStore[S]](
	t *testing.T,
	store S,
	resource workload.Resource,
	message port.OutboxMessage,
) {
	t.Helper()
	ctx := t.Context()

	abort := errAbortTransaction

	err := store.WithOutbox(ctx, message, func(tx S) error {
		err := tx.InsertWorkload(ctx, resource)
		if err != nil {
			return fmt.Errorf("insert workload: %w", err)
		}

		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatalf("rollback: %v", err)
	}

	_, err = store.ReadWorkload(ctx, resource.Workload.ID)
	if err == nil {
		t.Fatal("rolled back workload exists")
	}

	claim, err := store.PublishOutbox(ctx, func(port.OutboxMessage) error { return abort })
	must(t, err)

	if claim {
		t.Fatal("rolled back event exists")
	}

	invalid := message
	invalid.Subject = "*"

	err = store.WithOutbox(
		ctx,
		invalid,
		func(tx S) error { return tx.InsertWorkload(ctx, resource) },
	)
	if err == nil {
		t.Fatal("invalid event committed")
	}

	_, err = store.ReadWorkload(ctx, resource.Workload.ID)
	if err == nil {
		t.Fatal("workload committed without its event")
	}
}

func checkOutboxClaims[S OutboxStore[S]](
	t *testing.T,
	store, writer S,
	message port.OutboxMessage,
) {
	t.Helper()
	ctx := t.Context()
	abort := errPublishFailed

	// An unsuccessful publish leaves the same message available for retry.
	claim, err := store.PublishOutbox(ctx, func(port.OutboxMessage) error { return abort })
	if claim || !errors.Is(err, abort) {
		t.Fatalf("failed publish: %v, %v", claim, err)
	}

	start := make(chan struct{})

	const competitors = 2

	messages := make(chan port.OutboxMessage, competitors)
	results := make(chan error, competitors)

	for _, competitor := range []S{store, writer} {
		go func() {
			<-start

			_, err := competitor.PublishOutbox(ctx, func(actual port.OutboxMessage) error {
				messages <- actual

				return nil
			})
			results <- err
		}()
	}

	close(start)
	must(t, <-results)
	must(t, <-results)
	close(messages)

	if len(messages) != 1 || <-messages != message {
		t.Fatal("exactly one claimant must publish the original event")
	}
}
