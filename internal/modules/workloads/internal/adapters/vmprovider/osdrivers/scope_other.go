// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build !linux

package osdrivers

import (
	"context"
	"os/exec"
)

// A detached program has left already: on macOS, its own process group is outside a
// launchd job, and on Windows, it breaks away from the job object of its parent.
func leaveService(context.Context, *exec.Cmd, string) error { return nil }
