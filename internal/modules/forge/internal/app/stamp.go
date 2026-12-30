// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/platform/history"
)

// Stamp is when a change happens and who makes it, for a new record's times and
// for the history.
type Stamp struct {
	At    time.Time
	Actor history.Actor
}

// stamp is a change by an actor without an ID, at the clock's time. Neither
// database keeps more than microseconds.
func stamp(now func() time.Time, kind history.ActorKind) Stamp {
	return Stamp{
		At:    now().UTC().Truncate(time.Microsecond),
		Actor: history.Actor{Kind: kind, ID: ""},
	}
}

// saveSynced saves a record as the server has it from the forge: it normalizes
// it, writes it as a change that the server makes, and replaces it with what's
// stored.
func saveSynced[T any](
	ctx context.Context, record *T, normalize func(T) (T, error),
	write func(context.Context, T, Stamp) (T, error), now func() time.Time,
) error {
	wanted, err := normalize(*record)
	if err != nil {
		return fmt.Errorf("check record: %w", err)
	}

	*record, err = write(ctx, wanted, stamp(now, history.Server))
	if err != nil {
		return fmt.Errorf("save record: %w", err)
	}

	return nil
}
