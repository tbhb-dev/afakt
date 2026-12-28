// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"

	"golang.org/x/sys/unix"
)

// The errortype analyzer needs this to know how exec.ExitError is used.
var _ error = (*exec.ExitError)(nil)

var errNotChecked = errors.New("could not check the signature")

// allEnded reports whether no process of the group still runs. macOS refuses a signal to
// such a group until somebody has collected its processes.
func allEnded(group int) bool {
	members, err := unix.SysctlKinfoProcSlice("kern.proc.pgrp", group)

	return err == nil && !slices.ContainsFunc(members, func(member unix.KinfoProc) bool {
		return member.Proc.P_stat != zombie && member.Proc.P_flag&exiting == 0
	})
}

func signed(ctx context.Context, path, requirement string) (bool, error) {
	if requirement == "" {
		return true, nil
	}

	//nolint:gosec // The program is Apple's system verifier, with separate arguments.
	cmd := exec.CommandContext(ctx, "/usr/bin/codesign", "--verify", "-R", "="+requirement, path)
	cmd.Env = []string{}

	err := cmd.Run()
	if err == nil {
		return true, nil
	}

	_, refused := errors.AsType[*exec.ExitError](err)
	if refused && ctx.Err() == nil {
		return false, nil
	}

	// Some start errors match errors.ErrUnsupported, on which a caller may accept a file.
	return false, fmt.Errorf("%w of %q: %s", errNotChecked, path, err.Error())
}
