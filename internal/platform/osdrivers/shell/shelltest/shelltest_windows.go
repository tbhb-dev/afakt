// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package shelltest

import (
	"context"
	"os/exec"
	"strings"
)

// Read returns a command that writes each word of line, with a NUL after it, as the
// shell reads them. The first word is program, which doesn't run.
func Read(ctx context.Context, program, line string) *exec.Cmd {
	command := exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command", "-")
	// PowerShell has no program to name the words, so a function of that name does.
	command.Stdin = strings.NewReader("function " + program +
		" { foreach ($word in @('" + program + "') + $args) " +
		"{ [Console]::Out.Write($word + [char]0) } }\n" + line + "\n")

	return command
}
