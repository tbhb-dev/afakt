// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package check implements afaktup check.
package check

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

// Options supplies what the check command needs.
type Options struct {
	Stdout io.Writer
	Getenv func(string) string
	Run    func(context.Context) (release.Status, error)
}

// output is also what an installed afaktup reads when it tries a newer one. So
// these fields and v1 stay as they are, or no host updates itself any more.
//
//nolint:tagliatelle // The CLI's JSON has snake_case fields.
type output struct {
	SchemaVersion string `json:"schema_version"`
	Current       string `json:"current"` // Empty before the first install.
	Updater       string `json:"updater"`
	Newest        string `json:"newest"`
	Update        bool   `json:"update"`
}

const none = "not installed"

// NewCmdCheck constructs the check command and returns its output flags for usage errors.
func NewCmdCheck(opts Options) (*cobra.Command, *cli.OutputFlags) {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "check", "Compare the installed version with the newest release"
	cmd.Long = "Compare the installed afakt and afaktup with the newest release.\n\n" +
		"Exit status: 0 when both are up to date, 100 for an update, 1 on failure."
	cmd.Example = "  afaktup check --json"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	flags := cli.RegisterOutputFlags(cmd, "AFAKT_")
	cmd.RunE = runCheck(opts, flags)

	return cmd, flags
}

func runCheck(opts Options, flags *cli.OutputFlags) func(*cobra.Command, []string) error {
	return func(command *cobra.Command, _ []string) error {
		mode, err := flags.Mode(opts.Getenv, false)
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		status, err := opts.Run(command.Context())
		if err == nil {
			err = write(opts.Stdout, status, mode.Format == cli.ModeJSON)
		}

		if err != nil {
			return &cli.ModeError{Err: err, Mode: mode}
		}

		if status.Update {
			return new(cli.UpdateAvailableError)
		}

		return nil
	}
}

func write(out io.Writer, status release.Status, asJSON bool) error {
	if asJSON {
		return errors.Join(cli.WriteJSON(out, output{
			"v1", status.Current, status.Updater, status.Newest, status.Update,
		}))
	}

	_, err := fmt.Fprintf(out, "afakt    %s\nafaktup  %s\nnewest   %s\n",
		cmp.Or(status.Current, none), cmp.Or(status.Updater, none), status.Newest)

	return errors.Join(err)
}
