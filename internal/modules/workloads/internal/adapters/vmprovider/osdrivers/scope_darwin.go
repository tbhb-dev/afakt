// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers

import (
	"context"
	"os/exec"
)

// A session of its own, which a detached program has, is enough for launchd.
func leaveService(context.Context, *exec.Cmd, string) error { return nil }
