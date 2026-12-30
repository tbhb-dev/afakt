// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/database"
)

// NotPolling returns the workers that are marked as taking no work.
func (s *Store) NotPolling(ctx context.Context) ([]workloads.Unpolled, error) {
	var found []workloads.Unpolled

	err := s.each(ctx, func(rows *sql.Rows) error {
		var (
			key   string
			since database.Time
		)

		err := rows.Scan(&key, &since)
		if err != nil {
			return fmt.Errorf("read a worker that takes no work: %w", err)
		}

		identifier, err := s.db.PublicID("worker", key)
		found = append(found, workloads.Unpolled{ID: identifier, Since: since.Time})

		return errors.Join(err)
	}, `SELECT id, not_polling_since FROM workers
		WHERE removed_at IS NULL AND not_polling_since IS NOT NULL ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list the workers that take no work: %w", err)
	}

	return found, nil
}

// ClearNotPolling removes the mark of a worker, if it's still the one from since.
func (s *Store) ClearNotPolling(ctx context.Context, workerID string, since time.Time) error {
	key, err := s.db.ID("worker", workerID)
	if err != nil {
		return err
	}

	err = s.exec(ctx, `UPDATE workers SET not_polling_since=NULL
		WHERE id=$1 AND not_polling_since=$2`, key, s.db.TimeValue(since))
	if err != nil {
		return fmt.Errorf("clear the mark of a worker that takes work: %w", err)
	}

	return nil
}
