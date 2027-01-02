// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/domain"
)

// Patches reads the stored patches of instances.
type Patches interface {
	// ReadPatch returns the whole patch of an instance of the workload.
	ReadPatch(ctx context.Context, workloadID, instanceID string) ([]byte, error)
}

// Patch returns the stored patch of a launch's repository, byte for byte, and doesn't
// wait. The launch's result says whether there's one, so that the two always agree.
func (s Service) Patch(ctx context.Context, launchID string) ([]byte, error) {
	record, err := s.launch(ctx, launchID)

	switch {
	case err != nil:
		return nil, err
	case record.Launch.Workspace == nil:
		return nil, agents.ErrNoRepository
	case !record.Ended():
		return nil, agents.ErrPatchPending
	// An instance can end without a word on its patch, which is a missing one.
	case record.Result.Patch == nil:
		return nil, withoutPatch(record.Result)
	}

	patch, err := s.Patches.ReadPatch(ctx, record.WorkloadID, record.InstanceID)
	if err != nil {
		return nil, fmt.Errorf("read the launch's patch: %w", err)
	}

	return patch, nil
}

// withoutPatch is why a launch that ended has no patch.
func withoutPatch(result agents.Result) error {
	switch {
	case result.Outcome == agents.Lost:
		return agents.ErrPatchLost
	case result.Reason == domain.PatchTooLarge:
		return agents.ErrPatchTooLarge
	default:
		return agents.ErrPatchMissing
	}
}
