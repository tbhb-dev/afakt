// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package list shows the server's sign-ins.
package list

import (
	"context"
	"errors"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/authclient"
	"go.tbhb.dev/afakt/sdk/go/auth"
)

// Runner lists sign-ins in the requested format.
type Runner func(ctx context.Context, server *auth.ClientWithResponses, format string, out, diagnostic io.Writer) error

// NewCmdList constructs the sign-in list command.
func NewCmdList(opts authclient.Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "list", "List sign-ins"
	cmd.Long = cmd.Short + " with their computer names and certificate expiry.\n\n" +
		"Exit status is 0 on success or help, 1 on failure, and 2 on interrupt."
	cmd.Example = "  afakt auth list"
	cmd.Args = cli.WrapArgs(cobra.ExactArgs(0))
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		return opts.Run(cmd, func(server *auth.ClientWithResponses, format string) error {
			return run(cmd.Context(), server, format, cmd.OutOrStdout(), cmd.ErrOrStderr())
		})
	}

	return cmd
}

// Run writes the sign-ins the server returns.
func Run(
	ctx context.Context,
	server *auth.ClientWithResponses,
	format string,
	out, diagnostic io.Writer,
) error {
	records, err := authclient.ReadSessions(ctx, server)
	if err != nil {
		return err
	}

	if format == cli.ModeJSON {
		return errors.Join(cli.WriteJSON(out, map[string]any{
			"schema_version": "v1", "sessions": records,
		}))
	}

	if len(records) == 0 {
		_, err := fmt.Fprintln(diagnostic, "No sign-ins.")

		return errors.Join(err)
	}

	return writeTable(out, records)
}

func writeTable(out io.Writer, records []auth.AuthSession) error {
	const padding = 2

	table := tabwriter.NewWriter(out, 0, 0, padding, ' ', 0)
	_, _ = fmt.Fprintln(table, "ID\tCOMPUTER\tSIGNED IN\tCERTIFICATE EXPIRES")

	for _, record := range records {
		expires := "-"
		if record.CertificateExpiresAt != nil {
			expires = *record.CertificateExpiresAt
		}

		_, _ = fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", record.Id, cli.EscapeASCII(record.Computer),
			record.SignedInAt, expires)
	}

	return errors.Join(table.Flush())
}
