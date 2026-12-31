// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// SetWorkerLabels writes the labels that people set, and returns the worker as it is
// then. It fails with worker.ErrStale unless the worker with this ID is at this
// revision and not removed.
func (s Store) SetWorkerLabels(
	ctx context.Context, identifier string, revision uint64, labels map[string]string,
) (worker.Record, error) {
	encoded, err := json.Marshal(labels)
	if err != nil {
		return worker.Record{}, fmt.Errorf("encode labels: %w", err)
	}

	return s.changeWorker(ctx, identifier, revision, "user_labels", string(encoded))
}

// SetWorkerUnschedulable closes the worker to new workloads, or opens it, under the
// same condition as SetWorkerLabels. It changes nothing else about the worker.
func (s Store) SetWorkerUnschedulable(
	ctx context.Context, identifier string, revision uint64, unschedulable bool,
) (worker.Record, error) {
	return s.changeWorker(ctx, identifier, revision, "is_unschedulable", unschedulable)
}

// changeWorker writes one column that belongs to people, and raises the revision. One
// statement checks the worker and writes, and no report writes these columns.
func (s Store) changeWorker(
	ctx context.Context, identifier string, revision uint64, column string, value any,
) (worker.Record, error) {
	key, err := s.database.ID("worker", identifier)
	if err != nil {
		return worker.Record{}, err
	}

	// The column is a name from this file. SQLite numbers the values as they appear.
	query := "UPDATE workers SET " + column + "=$1,revision=revision+1,updated_at=" + s.database.Now() +
		" WHERE id=$2 AND revision=$3 AND removed_at IS NULL RETURNING " + workerColumns

	record, err := s.scanWorker(s.database.DB.QueryRowContext(ctx, query, value, key, revision))
	if errors.Is(err, sql.ErrNoRows) {
		return worker.Record{}, worker.ErrStale
	}

	return record, err
}
