// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"bytes"
	"context"
	"os/exec"
	"strconv"
)

// Paused reports whether a signal or a debugger has stopped the process. Without ps, as
// on Windows, none counts as stopped.
func Paused(ctx context.Context, pid int) bool {
	//nolint:gosec // A fixed program and a number.
	state, err := exec.CommandContext(ctx, "ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()

	return err == nil && bytes.ContainsAny(state, "TtX")
}
