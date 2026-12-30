// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// NewCmdVersion constructs the version command of program. With a nil mode, it prints
// only the build label of process. With a mode, it also has a JSON form.
func NewCmdVersion(
	program string, process Process, mode func() (OutputMode, error),
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = "version"
	cmd.Short = "Print the " + program + " version"
	cmd.Args = WrapArgs(cobra.NoArgs)
	cmd.RunE = func(command *cobra.Command, _ []string) error {
		var output OutputMode

		if mode != nil {
			var err error

			output, err = mode()
			if err != nil {
				return FlagErrorFunc(command, err)
			}
		}

		return writeVersion(process.Stdout, process.Version, output.Format)
	}

	return cmd
}

// writeVersion writes the build label in the selected format.
func writeVersion(out io.Writer, label, format string) error {
	var err error

	if format == ModeJSON {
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
