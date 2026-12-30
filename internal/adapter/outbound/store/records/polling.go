// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

// NotPolling returns the workers that are marked as taking no work.
func (s Store) NotPolling(ctx context.Context) ([]worker.Unpolled, error) {
	rows, err := s.database.DB.QueryContext(ctx, `SELECT id, not_polling_since FROM workers
		WHERE removed_at IS NULL AND not_polling_since IS NOT NULL ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list the workers that take no work: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var found []worker.Unpolled

	for rows.Next() {
		var (
			key   string
			since dialect.Time
		)

		err = rows.Scan(&key, &since)
		if err == nil {
			key, err = s.database.PublicID("worker", key)
		}

		if err != nil {
			return nil, fmt.Errorf("read a worker that takes no work: %w", err)
		}

		found = append(found, worker.Unpolled{ID: key, Since: since.Time})
	}

	return found, errors.Join(rows.Err())
}

// ClearNotPolling removes the mark of a worker, if it's still the one from since.
func (s Store) ClearNotPolling(ctx context.Context, identifier string, since time.Time) error {
	key, err := s.database.ID("worker", identifier)
	if err != nil {
		return err
	}

	_, err = s.database.DB.ExecContext(ctx, `UPDATE workers SET not_polling_since=NULL
		WHERE id=$1 AND not_polling_since=$2`, key, s.database.TimeValue(since))
	if err != nil {
		return fmt.Errorf("clear the mark of a worker that takes work: %w", err)
	}

	return nil
}
