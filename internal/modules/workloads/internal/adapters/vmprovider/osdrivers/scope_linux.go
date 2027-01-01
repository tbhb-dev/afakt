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
	"slices"
	"strconv"
	"time"
)

// probeLimit is how long the user manager has to make a scope for nothing.
const probeLimit = 5 * time.Second

// leaveService starts command through systemd-run, which makes the scope, keeps the
// inherited files, and then becomes the command with the same process ID.
func leaveService(ctx context.Context, command *exec.Cmd, unit string) error {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		runtime = filepath.Join("/run/user", strconv.Itoa(os.Getuid()))
	}

	manager := "XDG_RUNTIME_DIR=" + runtime

	// Without a user manager, systemd-run ends without the command, so ask first.
	ctx, cancel := context.WithTimeout(ctx, probeLimit)
	defer cancel()

	// A scope may have cgroups of its own, and the kernel's end of one process in it
	// for its memory doesn't end the others.
	probe := exec.CommandContext(ctx, "systemd-run", "--user", "--scope", "--quiet",
		"--collect", "--property=Delegate=yes", "--property=OOMPolicy=continue", "--", "true")
	probe.Env = append(probe.Environ(), manager)

	output, err := probe.CombinedOutput()
	if err != nil {
		return fmt.Errorf("no systemd user manager: %w: %s", err, bytes.TrimSpace(output))
	}

	scope := probe.Args[:len(probe.Args)-2] // Without what the probe ran.
	command.Args = slices.Concat(
		scope, []string{"--unit=" + unit, "--", command.Path}, command.Args[1:],
	)
	command.Path = probe.Path
	command.Env = append(command.Environ(), manager)

	return nil
}
