// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import (
	"errors"

	"github.com/spf13/cobra"
)

var (
	errConfigShow  = errors.New("afakt config show isn't available yet")
	errConfigCheck = errors.New("afakt config check isn't available yet")
)

// NewCmdConfig constructs the configuration command group. Its commands only report that
// they aren't available, so they read no configuration.
func NewCmdConfig(process Process, output *OutputFlags) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "config", "Inspect afakt configuration"
	cmd.Args = WrapArgs(cobra.NoArgs)
	cmd.AddCommand(
		NewCmdConfigShow(process, output, func([]string) error { return errConfigShow }),
		NewCmdConfigCheck(process, output, func() error { return errConfigCheck }),
	)

	return cmd
}

// NewCmdConfigShow constructs the config show command.
func NewCmdConfigShow(
	process Process, output *OutputFlags, run func([]string) error,
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "show [KEY]", "Show configuration values and where they come from"
	cmd.Args = WrapArgs(cobra.MaximumNArgs(1))
	cmd.RunE = func(command *cobra.Command, args []string) error {
		return runInMode(command, process, output, func() error { return run(args) })
	}

	return cmd
}

// NewCmdConfigCheck constructs the config check command.
func NewCmdConfigCheck(
	process Process, output *OutputFlags, run func() error,
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "check", "Check configuration files without starting anything"
	cmd.Args = WrapArgs(cobra.NoArgs)
	cmd.RunE = func(command *cobra.Command, _ []string) error {
		return runInMode(command, process, output, run)
	}

	return cmd
}

// runInMode calls run, and gives its error the output format of command.
func runInMode(
	command *cobra.Command, process Process, output *OutputFlags, run func() error,
) error {
	mode, err := process.ReadOutput(output, command.OutOrStdout())
	if err != nil {
		return FlagErrorFunc(command, err)
	}

	err = run()
	if err != nil {
		return &ModeError{Err: err, Mode: mode.OutputMode}
	}

	return nil
}
