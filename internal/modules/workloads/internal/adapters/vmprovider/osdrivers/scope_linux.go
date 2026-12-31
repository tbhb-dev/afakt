// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

// probeLimit is how long the user manager has to make a scope for nothing.
const probeLimit = 5 * time.Second

// scopeArguments make a scope that may have cgroups of its own, and in which the
// kernel's end of one process for its memory doesn't end the others.
func scopeArguments() []string {
	return []string{
		"--user", "--scope", "--quiet", "--collect",
		"--property=Delegate=yes", "--property=OOMPolicy=continue",
	}
}

// leaveService starts command through systemd-run, which makes the scope, keeps the
// inherited files, and then becomes the command with the same process ID.
func leaveService(ctx context.Context, command *exec.Cmd, unit string) error {
	systemdRun, err := exec.LookPath("systemd-run")
	if err != nil {
		return fmt.Errorf("no systemd: %w", err)
	}

	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		runtime = filepath.Join("/run/user", strconv.Itoa(os.Getuid()))
	}

	manager := "XDG_RUNTIME_DIR=" + runtime

	// Without a user manager, systemd-run ends without the command, so ask first.
	ctx, cancel := context.WithTimeout(ctx, probeLimit)
	defer cancel()

	//nolint:gosec // The program is systemd-run, with fixed arguments.
	probe := exec.CommandContext(ctx, systemdRun, append(scopeArguments(), "--", "true")...)
	probe.Env = append(probe.Environ(), manager)

	output, err := probe.CombinedOutput()
	if err != nil {
		return fmt.Errorf("no systemd user manager: %w: %s", err, bytes.TrimSpace(output))
	}

	args := append([]string{systemdRun}, scopeArguments()...)
	args = append(args, "--unit="+unit, "--", command.Path)
	command.Args = append(args, command.Args[1:]...)
	command.Path = systemdRun
	command.Env = append(command.Environ(), manager)

	return nil
}
