// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package version reports the af build label.
package version

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// NewCmdVersion constructs the version command.
func NewCmdVersion(
	deps factory.Factory,
	mode func() (cmdutil.OutputMode, error),
	run func(io.Writer, string, string) error,
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = "version"
	cmd.Short = "Print the af version"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		output, err := mode()
		if err != nil {
			return cmdutil.FlagErrorFunc(c, err)
		}

		return run(deps.Stdout, deps.Version, output.Format)
	}

	return cmd
}

// Run writes the build label in the selected format.
func Run(out io.Writer, label, format string) error {
	var err error

	if format == cmdutil.ModeJSON {
		result := map[string]string{"schema_version": "v1", "version": label}
		err = json.NewEncoder(out).Encode(result)
	} else {
		_, err = fmt.Fprintln(out, label)
	}

	if err != nil {
		return fmt.Errorf("write version: %w", err)
	}

	return nil
}
