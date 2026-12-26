// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package macos provides facilities of the macOS host.
package macos

import (
	"context"
	"os/exec"
)

// GroupsSupported reports whether the host can end a vendor's process group.
const GroupsSupported = true

// VerifySignature checks a file against an Apple code requirement. An empty
// requirement asks for no check.
func VerifySignature(ctx context.Context, path, requirement string) bool {
	if requirement == "" {
		return true
	}

	//nolint:gosec // The program is Apple's system verifier, with separate arguments.
	cmd := exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "-R", "="+requirement, path)
	cmd.Env = []string{}

	return cmd.Run() == nil
}
