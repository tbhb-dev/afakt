// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package generateid defines the af kb generate-id command.
package generateid

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/typeid"
)

//nolint:tagliatelle // The CLI schema requires snake_case fields.
type report struct {
	SchemaVersion string `json:"schema_version"`
	ID            string `json:"id"`
}

// NewCmdGenerateID constructs the generate-id command. The ID holds the time
// that now returns.
func NewCmdGenerateID(
	deps factory.Factory, mode func() (cmdutil.OutputMode, error), now func() time.Time,
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "generate-id", "Print a new ID for a record"
	cmd.Long = "Print a new ID for the x-afakt-id field of a record or page.\n" +
		"Exit 0 with the ID, and 1 for a wrong argument or a failed write."
	cmd.Example = "  af kb generate-id"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(command *cobra.Command, _ []string) error {
		output, err := mode()
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		id := typeid.Suffix(now())

		if output.Format == cmdutil.ModeJSON {
			err = cmdutil.WriteJSON(deps.Stdout, report{SchemaVersion: "v1", ID: id})
		} else {
			_, err = fmt.Fprintln(deps.Stdout, id)
		}

		if err != nil {
			return fmt.Errorf("write ID: %w", err)
		}

		return nil
	}

	return cmd
}
