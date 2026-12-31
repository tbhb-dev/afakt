// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"fmt"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

var errBoot = errors.New("the supervisor ended")

// A workspace that didn't get its files ends the start with that reason, and
// the worker's own word about the failed boot doesn't take its place.
func TestRefusedWorkspaceEndsTheStart(t *testing.T) {
	t.Parallel()

	refused := fmt.Errorf("supervise: %w", &workloads.WorkspaceError{
		Reason: workloads.BranchNotFoundReason, Err: errBoot,
	})

	for name, row := range map[string]struct {
		failure error
		want    string
	}{
		"a refusal of the repository": {refused, workloads.BranchNotFoundReason},
		"another failure":             {errBoot, workloads.BootFailedReason},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			endsWith(t, row.failure, row.want)
		})
	}
}

// endsWith fails a boot with failure, as the supervisor and then the worker see
// it, and checks the reason of the start.
func endsWith(t *testing.T, failure error, want string) {
	t.Helper()

	provider := managedProvider(t)
	wanted := anIntent()

	err := provider.Intend(wanted)
	if err != nil {
		t.Fatal(err)
	}

	err = recorderOf(provider.Folder(wanted.WorkloadID)).startFailed(failure)
	if err != nil {
		t.Fatal(err)
	}

	err = provider.bootFailed(only(t, provider), failure)
	if err != nil {
		t.Fatal(err)
	}

	cause := only(t, provider).Cause
	if cause == nil || cause.Reason != want {
		t.Errorf("cause = %+v, want the reason %s", cause, want)
	}
}

// only returns the one start that the provider has.
func only(t *testing.T, provider Provider) workloads.Folder {
	t.Helper()

	found := provider.Starts(t.Context())
	if len(found.Starts) != 1 {
		t.Fatalf("starts = %+v, %v", found.Starts, found.Unread)
	}

	return found.Starts[0]
}

// A workload without a start from the server keeps no records.
func TestRefusedWorkspaceWithoutRecords(t *testing.T) {
	t.Parallel()

	var none *recorder

	err := none.startFailed(&workloads.WorkspaceError{
		Reason: workloads.WorkspaceFullReason, Err: errBoot,
	})
	if err != nil {
		t.Error(err)
	}
}
