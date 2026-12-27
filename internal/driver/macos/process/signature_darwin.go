// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
)

// The errortype analyzer needs this to know how exec.ExitError is used.
var _ error = (*exec.ExitError)(nil)

var errNotChecked = errors.New("could not check the signature")

// Signed reports whether the file at path meets an Apple code requirement. Every file
// meets an empty one.
func (System) Signed(ctx context.Context, path, requirement string) (bool, error) {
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
