// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers

import (
	"context"
	"os/exec"
)

// A detached program asks to leave the job of the program that starts it, and
// afakt installs no service on Windows yet.
func leaveService(context.Context, *exec.Cmd, string) error { return nil }
