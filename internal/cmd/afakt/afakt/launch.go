// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt

import (
	"errors"
	"os/exec"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/cmdutil/service"
	"go.tbhb.dev/afakt/internal/support/program"
)

// The errortype analyzer needs this to know how exec.ExitError is used.
var _ error = (*exec.ExitError)(nil)

// launch returns a handler that turns afakt into the program afakt-NAME, which is
// installed beside it.
func launch(name string) service.Handler {
	return func(cmd *cobra.Command, options map[string]string) error {
		path, err := program.Find("afakt-" + name)
		if err != nil {
			return errors.Join(err)
		}

		return become(cmd, path, service.Args(options))
	}
}

//coverage:ignore TestScripts in test/e2e/afakt runs it in a child process.
func become(cmd *cobra.Command, path string, args []string) error {
	// Where the program runs beside this one, an interrupt reaches both. So the
	// command's context must not end it.
	//nolint:gosec,noctx // A program of the same release. See above.
	child := exec.Command(path, args...)
	child.Stdin = cmd.InOrStdin()
	child.Stdout, child.Stderr = cmd.OutOrStdout(), cmd.ErrOrStderr()

	err := program.Become(child)
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		// The program has already said why.
		return &cmdutil.SilentError{Err: &cmdutil.ExitError{ExitCode: exit.ExitCode()}}
	}

	return errors.Join(err)
}
