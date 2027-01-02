// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package shelltest

import (
	"context"
	"os/exec"
	"strings"
)

// Read returns a command that writes each word of line, with a NUL after it, as the
// shell reads them. The first word is the program, which doesn't run.
func Read(ctx context.Context, _, line string) *exec.Cmd {
	command := exec.CommandContext(ctx, "/bin/sh")
	command.Stdin = strings.NewReader(`printf '%s\0' ` + line)

	return command
}
