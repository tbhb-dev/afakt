// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package generateid defines the af kb generate-id command.
package generateid

import (
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

//nolint:tagliatelle // The CLI schema requires snake_case fields.
type report struct {
	SchemaVersion string `json:"schema_version"`
	ID            string `json:"id"`
}

// Options holds the dependencies of the generate-id command.
type Options struct {
	Stdout  io.Writer
	Mode    func() (cli.OutputMode, error)
	Now     func() time.Time
	IDBytes func() [10]byte
}

// NewCmdGenerateID constructs the generate-id command. The ID holds the time
// that opts.Now returns and the bytes of opts.IDBytes.
func NewCmdGenerateID(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "generate-id", "Print a new ID for a record"
	cmd.Long = "Print a new ID for the x-afakt-id field of a record or page.\n" +
		"The output is the ID alone, for agents too, unless an option asks for JSON.\n" +
		"Exit 0 with the ID, and 1 for a wrong argument or a failed write."
	cmd.Example = "  af kb generate-id"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(command *cobra.Command, _ []string) error {
		// mode checks the options. Its format doesn't count, because an agent or
		// AFAKT_OUTPUT would turn the one ID to paste into JSON.
		_, err := opts.Mode()
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		newID := typeid.Suffix(opts.Now(), opts.IDBytes())

		if command.Flag(cli.ModeJSON).Value.String() == "true" ||
			command.Flag("format").Value.String() == cli.ModeJSON {
			err = cli.WriteJSON(opts.Stdout, report{SchemaVersion: "v1", ID: newID})
		} else {
			_, err = fmt.Fprintln(opts.Stdout, newID)
		}

		if err != nil {
			return fmt.Errorf("write ID: %w", err)
		}

		return nil
	}

	return cmd
}
