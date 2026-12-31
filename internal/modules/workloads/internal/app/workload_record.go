// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// WorkloadReader answers what people and other modules ask about the server's workloads.
type WorkloadReader struct{ store RecordStore }

// NewWorkloadReader reads the workloads in d.Store.
func NewWorkloadReader(d Deps) WorkloadReader { return WorkloadReader{store: d.Store} }

// GetWorkload returns a project's workload, also after it has ended.
func (r WorkloadReader) GetWorkload(
	ctx context.Context, projectID, workloadID string,
) (workloads.WorkloadRecord, error) {
	found, err := r.GetWorkloadsByIDs(ctx, projectID, []string{workloadID})
	if err == nil && len(found) == 0 {
		err = workloads.ErrWorkloadNotFound
	}

	if err != nil {
		return workloads.WorkloadRecord{}, err
	}

	return found[0], nil
}

// GetWorkloadsByIDs returns the project's workloads with these IDs. It leaves out
// an ID that the project doesn't have. A module that lists asks once for a page.
func (r WorkloadReader) GetWorkloadsByIDs(
	ctx context.Context, projectID string, ids []string,
) ([]workloads.WorkloadRecord, error) {
	if len(ids) == 0 {
		return []workloads.WorkloadRecord{}, nil
	}

	found, err := r.store.GetWorkloadsByIDs(ctx, projectID, ids)

	return found, errors.Join(err)
}

// GetInstance returns one instance of a workload, also an ended one.
func (r WorkloadReader) GetInstance(
	ctx context.Context, projectID, workloadID, instanceID string,
) (workloads.Instance, error) {
	instance, err := r.store.ReadInstance(ctx, projectID, workloadID, instanceID)

	return instance, errors.Join(err)
}
