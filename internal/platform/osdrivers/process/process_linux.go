// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
)

// allEnded is always false: Linux accepts a signal to a group whose processes have all
// ended, so a refusal has another reason.
func allEnded(int) bool { return false }

// ownScope has systemd-run start command in a scope. Delegate lets a command keep
// cgroups of its own, and the OOM policy keeps the scope when the kernel ends one
// of its processes.
func ownScope(ctx context.Context, command *exec.Cmd, unit string) error {
	run, err := exec.LookPath("systemd-run")
	if err != nil {
		return fmt.Errorf("find systemd-run: %w", err)
	}

	runtime := cmp.Or(os.Getenv("XDG_RUNTIME_DIR"), "/run/user/"+strconv.Itoa(os.Getuid()))
	env := command.Env
	if env == nil {
		env = os.Environ()
	}

	env = append(slices.Clip(env), "XDG_RUNTIME_DIR="+runtime)
	options := []string{
		"--user", "--scope", "--quiet", "--collect",
		"--property=Delegate=yes", "--property=OOMPolicy=continue",
	}

	// A trial first, because a failure of the real one would end the command
	// before it starts.
	//nolint:gosec // systemd-run from the path, with fixed options.
	trial := exec.CommandContext(ctx, run, slices.Concat(options, []string{"--", "true"})...)
	trial.Env = env

	output, err := trial.CombinedOutput()
	if err != nil {
		return fmt.Errorf("start a systemd scope: %w: %s", err, bytes.TrimSpace(output))
	}

	command.Args = slices.Concat(
		[]string{run}, options, []string{"--unit=" + unit, "--", command.Path}, command.Args[1:],
	)
	command.Path, command.Env = run, env

	return nil
}
