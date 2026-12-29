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

	"go.tbhb.dev/afakt/internal/cmd/afaktup/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/release"
)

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

// NewCmdCheck constructs the check command.
func NewCmdCheck(
	deps factory.Factory, run func(context.Context) (release.Status, error),
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "check", "Compare the installed version with the newest release"
	cmd.Long = "Compare the installed afakt and afaktup with the newest release.\n\n" +
		"Exit status: 0 when both are up to date, 100 for an update, 1 on failure."
	cmd.Example = "  afaktup check --json"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	flags := cmdutil.RegisterOutputFlags(cmd)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		mode, err := flags.Mode(deps.Getenv, false)
		if err != nil {
			return cmdutil.FlagErrorFunc(cmd, err)
		}

		status, err := run(cmd.Context())
		if err == nil {
			err = write(deps.Stdout, status, mode.Format == cmdutil.ModeJSON)
		}

		if err != nil {
			return &cmdutil.ModeError{Err: err, Mode: mode}
		}

		if status.Update {
			return new(cmdutil.UpdateAvailableError)
		}

		return nil
	}

	return cmd
}

func write(out io.Writer, status release.Status, asJSON bool) error {
	if asJSON {
		return errors.Join(cmdutil.WriteJSON(out, output{
			"v1", status.Current, status.Updater, status.Newest, status.Update,
		}))
	}

	_, err := fmt.Fprintf(out, "afakt    %s\nafaktup  %s\nnewest   %s\n",
		cmp.Or(status.Current, none), cmp.Or(status.Updater, none), status.Newest)

	return errors.Join(err)
}
