// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package logout ends af's sign-in and clears its local credentials.
package logout

import (
	"cmp"
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/authfailure"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// EndRemote is called under the local sign-in lock before deleting the record.
type EndRemote = func(context.Context, identity.LocalSignIn, spiffe.Key) error

// Options supplies the local state and the remote sign-out.
type Options struct {
	Process        cli.Process
	Output         *cli.OutputFlags
	Program, Admin string
	SignOut        func(context.Context, EndRemote) (identity.LocalSignIn, error, error)
	End            EndRemote
	Now            func() time.Time
}

// Runner ends the local and remote sign-in.
type Runner func(context.Context, Options, cli.OutputMode, io.Writer) error

// NewCmdLogout constructs the logout command.
func NewCmdLogout(opts Options, run Runner) *cobra.Command {
	program := cmp.Or(opts.Program, "af")

	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "logout", "End this computer's sign-in"
	cmd.Long = cmd.Short + " and clear local credentials.\n\n" +
		"Exit status: 0 when local credentials are cleared or\n" +
		"on help, 1 on failure, and 2 on interruption."
	cmd.Example = "  " + program + " auth logout\n  " +
		program + " auth logout --json"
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

	warning, remove := remoteWarning(opts, saved, remote)

	if cleanup != nil {
		return cleanupError(cleanup, warning, remove)
	}

	if mode.Format == cli.ModeJSON {
		return writeJSON(out, saved.ClientID != "" && remote == nil, warning, remove)
	}

	return writeText(out, remote == nil, warning, remove)
}

func remoteWarning(opts Options, saved identity.LocalSignIn, remote error) (string, string) {
	if remote == nil {
		return "", ""
	}

	if errors.Is(remote, identity.ErrAFExpired) || certExpired(saved.Certificate, opts.Now) {
		return "The saved certificate has expired already.", ""
	}

	remove := opts.Admin + " auth delete " + cli.EscapeASCII(saved.ClientID)
	warning := "The server could not confirm sign-out. Certificates and\n" +
		"open streams can continue until they expire or you run:"

	if saved.ClientID == "" {
		warning += "\n" + opts.Admin + " auth list (to find the sign-in ID), then:"
		remove += "ID"
	}

	return warning, remove
}

func cleanupError(cleanup error, warning, remove string) error {
	message := authfailure.CleanText(cleanup.Error())
	if warning != "" {
		message += ". " + warning
	}

	if remove != "" {
		message += " " + remove
	}

	return authfailure.Hinted("sign-out-cleanup-failed", message, remove)
}

func writeJSON(out io.Writer, confirmed bool, warning, remove string) error {
	fields := map[string]any{
		"schema_version":   "v1",
		"local_removed":    true,
		"server_confirmed": confirmed,
	}
	if warning != "" {
		fields["warning"] = warning
	}

	if remove != "" {
		fields["revoke_command"] = remove
	}

	return cli.WriteJSON(out, fields)
}

func writeText(out io.Writer, confirmed bool, warning, remove string) error {
	if confirmed {
		_, err := io.WriteString(out, "Signed out.\n")

		return errors.Join(err)
	}

	if remove == "" {
		_, err := fmt.Fprintf(out, "Signed out on this computer.\n%s\n", warning)

		return errors.Join(err)
	}

	_, err := fmt.Fprintf(out, "Signed out on this computer.\n%s\n%s\n", warning, remove)

	return errors.Join(err)
}

func certExpired(certificate string, now func() time.Time) bool {
	if certificate == "" || now == nil {
		return false
	}

	block, rest := pem.Decode([]byte(certificate))
	if block == nil || block.Type != "CERTIFICATE" || len(rest) != 0 {
		return false
	}

	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return false
	}

	return !now().Before(leaf.NotAfter)
}
