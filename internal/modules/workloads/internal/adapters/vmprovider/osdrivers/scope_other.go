// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !linux && !windows

package osdrivers

import (
	"context"
	"os/exec"
)

// LeaveService leaves command as it is, because a detached program has left already:
// on macOS, its own process group is outside a launchd job.
func LeaveService(context.Context, *exec.Cmd, string) error { return nil }
