// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers

import (
	"context"
	"os/exec"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/windows/jobobject"
)

// LeaveService checks whether a detached command can leave this process's job.
// It returns [workloads.ErrNoBreakaway] if the job forbids breakaway.
func LeaveService(context.Context, *exec.Cmd, string) error {
	allowed, err := jobobject.CurrentAllowsBreakaway()
	if err != nil {
		return err
	}

	if !allowed {
		return workloads.ErrNoBreakaway
	}

	return nil
}
