// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osdrivers

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// probeLimit is how long the user manager has to make a scope for nothing.
const probeLimit = 5 * time.Second

// LeaveService makes command, which isn't started yet, run outside the service of
// this program, so that a stop of the service doesn't end it. It starts through
// systemd-run, which makes a scope with the name unit, keeps the inherited files, and
// then becomes the command with the same process ID. An error says why command stays,
// and leaves it as it was.
func LeaveService(ctx context.Context, command *exec.Cmd, unit string) error {
	manager := "XDG_RUNTIME_DIR=" + cmp.Or(os.Getenv("XDG_RUNTIME_DIR"),
		"/run/user/"+strconv.Itoa(os.Getuid()))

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
		return fmt.Errorf(
			"%w: no systemd user manager: %w: %s",
			workloads.ErrNoScope,
			err,
			bytes.TrimSpace(output),
		)
	}

	command.Args = slices.Concat(probe.Args[:len(probe.Args)-2], // Without what the probe ran.
		[]string{"--unit=" + unit, "--", command.Path}, command.Args[1:])
	command.Path = probe.Path
	command.Env = append(command.Environ(), manager)

	return nil
}
