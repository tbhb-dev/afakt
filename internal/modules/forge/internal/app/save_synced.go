// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/platform/history"
)

// saveSynced saves a record as the server has it from the forge: it normalizes
// it, writes it as a change that the server makes, and replaces it with what's
// stored.
func saveSynced[T any](
	ctx context.Context, record *T, normalize func(T) (T, error),
	write func(context.Context, T, Attribution) (T, error), now func() time.Time,
) error {
	wanted, err := normalize(*record)
	if err != nil {
		return fmt.Errorf("check record: %w", err)
	}

	*record, err = write(ctx, wanted, newAttribution(now, history.Server))
	if err != nil {
		return fmt.Errorf("save record: %w", err)
	}

	return nil
}
