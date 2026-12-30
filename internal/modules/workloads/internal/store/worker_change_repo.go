// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"encoding/json/v2"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// SetWorkerLabels writes the labels that people set, and returns the worker as it
// is then. It fails with [workloads.ErrStale] unless the worker with this ID is at
// this revision and not removed.
func (s *Store) SetWorkerLabels(
	ctx context.Context, workerID string, revision uint64, labels map[string]string,
) (workloads.WorkerRecord, error) {
	encoded, err := json.Marshal(labels)
	if err != nil {
		return workloads.WorkerRecord{}, fmt.Errorf("encode labels: %w", err)
	}

	return s.changeWorker(ctx, workerID, revision, "user_labels", string(encoded))
}

// SetWorkerUnschedulable closes the worker to new workloads, or opens it, under
// the same condition as SetWorkerLabels. It changes nothing else about the worker.
func (s *Store) SetWorkerUnschedulable(
	ctx context.Context, workerID string, revision uint64, unschedulable bool,
) (workloads.WorkerRecord, error) {
	return s.changeWorker(ctx, workerID, revision, "is_unschedulable", unschedulable)
}

// changeWorker writes one column that belongs to people, and raises the revision.
// One statement checks the worker and writes, and no report writes these columns.
func (s *Store) changeWorker(
	ctx context.Context, workerID string, revision uint64, column string, value any,
) (workloads.WorkerRecord, error) {
	key, err := s.db.ID("worker", workerID)
	if err != nil {
		return workloads.WorkerRecord{}, err
	}

	// The column is a name from this file. SQLite numbers the values as they appear.
	query := "UPDATE workers SET " + column + "=$1,revision=revision+1,updated_at=" + s.db.Now() +
		" WHERE id=$2 AND revision=$3 AND removed_at IS NULL RETURNING " + workerColumns

	return s.oneWorker(ctx, workloads.ErrStale, query, value, key, revision)
}
