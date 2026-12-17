// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"context"

	"go.tbhb.dev/afakt/internal/domain/execution"
	"go.tbhb.dev/afakt/internal/domain/llm"
)

// Ownership is a serializable snapshot. Writes through Store commit together.
type Ownership struct {
	Store     AgentStore
	Launches  []execution.AgentLaunch
	Workloads []execution.Workload
}

// AgentStore saves new records with an empty ID and updates existing records by ID.
type AgentStore interface {
	WithOwnership(ctx context.Context, change func(Ownership) error) error
	SaveRequest(ctx context.Context, value execution.LaunchRequest) (execution.LaunchRequest, error)
	Request(ctx context.Context, id string) (execution.LaunchRequest, error)
	SaveLaunch(ctx context.Context, value execution.AgentLaunch) (execution.AgentLaunch, error)
	Launch(ctx context.Context, id string) (execution.AgentLaunch, error)
	SaveWorkload(ctx context.Context, value execution.Workload) (execution.Workload, error)
	Workload(ctx context.Context, id string) (execution.Workload, error)
	SaveProfile(ctx context.Context, value llm.CredentialProfile) (llm.CredentialProfile, error)
	Profile(ctx context.Context, id string) (llm.CredentialProfile, error)
	Outbox(ctx context.Context, after int64) (Change, error)
}

// Change is a committed snapshot in outbox sequence order.
type Change struct {
	Seq                           int64
	RecordID, Kind, Project, Body string
}
