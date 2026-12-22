// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"context"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// WorkloadStore persists independent workloads and compares lease generations.
type WorkloadStore interface {
	InsertWorkload(ctx context.Context, record workload.Resource) error
	ReadWorkload(ctx context.Context, id string) (workload.Resource, error)
	UpdateWorkloadState(
		ctx context.Context, owner workload.Owner, from, next workload.State, generation uint64,
	) error
}
