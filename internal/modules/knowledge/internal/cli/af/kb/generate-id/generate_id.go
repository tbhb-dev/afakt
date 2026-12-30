// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package generateid defines the af kb generate-id command.
package generateid

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	cmdutil "go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

//nolint:tagliatelle // The CLI schema requires snake_case fields.
type report struct {
	SchemaVersion string `json:"schema_version"`
	ID            string `json:"id"`
}

// NewCmdGenerateID constructs the generate-id command. The ID holds the time
// that now returns and the bytes of deps.IDBytes.
func NewCmdGenerateID(
	deps factory.Factory, mode func() (cmdutil.OutputMode, error), now func() time.Time,
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "generate-id", "Print a new ID for a record"
	cmd.Long = "Print a new ID for the x-afakt-id field of a record or page.\n" +
		"The output is the ID alone, for agents too, unless an option asks for JSON.\n" +
		"Exit 0 with the ID, and 1 for a wrong argument or a failed write."
	cmd.Example = "  af kb generate-id"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(command *cobra.Command, _ []string) error {
		// mode checks the options. Its format doesn't count, because an agent or
		// AFAKT_OUTPUT would turn the one ID to paste into JSON.
		_, err := mode()
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		newID := typeid.Suffix(now(), deps.IDBytes())

		if command.Flag(cmdutil.ModeJSON).Value.String() == "true" ||
			command.Flag("format").Value.String() == cmdutil.ModeJSON {
			err = cmdutil.WriteJSON(deps.Stdout, report{SchemaVersion: "v1", ID: newID})
		} else {
			_, err = fmt.Fprintln(deps.Stdout, newID)
		}

		if err != nil {
			return fmt.Errorf("write ID: %w", err)
		}

		return nil
	}

	return cmd
}
