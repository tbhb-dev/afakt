// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package logout ends af's sign-in and clears its local credentials.
package logout

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// EndRemote is called under the local sign-in lock before deleting the record.
type EndRemote = func(context.Context, identity.LocalSignIn, spiffe.Key) error

// Options supplies the local state and the remote sign-out.
type Options struct {
	Process cli.Process
	Output  *cli.OutputFlags
	Admin   string
	SignOut func(context.Context, EndRemote) (identity.LocalSignIn, error, error)
	End     EndRemote
}

// Runner ends the local and remote sign-in.
type Runner func(context.Context, Options, cli.OutputMode, io.Writer) error

// NewCmdLogout constructs the logout command.
func NewCmdLogout(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "logout", "End this computer's sign-in"
	cmd.Args = cli.WrapArgs(cli.CommandGroupArgs)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		mode, err := opts.Output.Mode(opts.Process.Getenv, cli.IsTerminal(cmd.OutOrStdout()))
		if err != nil {
			return cli.FlagErrorFunc(cmd, err)
		}

		err = run(cmd.Context(), opts, mode, cmd.OutOrStdout())
		if err != nil {
			return &cli.ModeError{Err: err, Mode: mode}
		}

		return nil
	}

	return cmd
}

// Run reports whether the server confirmed that the sign-in ended.
func Run(ctx context.Context, opts Options, mode cli.OutputMode, out io.Writer) error {
	saved, remote, cleanup := opts.SignOut(ctx, opts.End)
	if errors.Is(cleanup, identity.ErrInWorkload) {
		return cli.NewCodeError("in-workload", "A workload uses its own identity from the host.")
	}

	var warning, remove string

	if remote != nil {
		remove = opts.Admin + " auth delete " + cli.EscapeASCII(saved.ClientID)
		warning = "The server could not confirm sign-out. Certificates and\n" +
			"open streams can continue until they expire or you run:"

		if saved.ClientID == "" {
			warning += "\n" + opts.Admin + " auth list (to find the sign-in ID), then:"
			remove += "ID"
		}
	}

	if cleanup != nil {
		message := cli.Escape(cleanup.Error())
		if remote != nil {
			message += ". " + warning + " " + remove
		}

		return cli.NewCodeError("sign-out-cleanup-failed", message)
	}

	if mode.Format == cli.ModeJSON {
		return cli.WriteJSON(out, result{
			LocalRemoved: true, ServerConfirmed: saved.ClientID != "" && remote == nil,
			Warning: warning, RevokeCommand: remove,
		})
	}

	if remote == nil {
		_, err := io.WriteString(out, "Signed out.\n")

		return errors.Join(err)
	}

	_, err := fmt.Fprintf(out, "Signed out on this computer.\n%s\n%s\n", warning, remove)

	return errors.Join(err)
}

type result struct {
	LocalRemoved    bool   `json:"localRemoved"`
	ServerConfirmed bool   `json:"serverConfirmed"`
	Warning         string `json:"warning,omitempty"`
	RevokeCommand   string `json:"revokeCommand,omitempty"`
}
