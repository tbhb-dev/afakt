// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package list shows sign-in token metadata.
package list

import (
	"context"
	"errors"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/client"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/token/tokens"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/sdk/go/auth"
)

// Runner lists sign-in tokens in the requested format.
type Runner func(ctx context.Context, server *auth.ClientWithResponses, format string, out io.Writer) error

// NewCmdList constructs the token list command.
func NewCmdList(opts client.Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "list", "List sign-in tokens"
	cmd.Long = cmd.Short + " with their expiry and who used them.\n\n" +
		"Exit status is 0 on success or help, 1 on failure, and 2 on interrupt."
	cmd.Example = "  afakt auth token list"
	cmd.Args = cli.WrapArgs(cobra.ExactArgs(0))
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		return opts.Run(cmd, func(server *auth.ClientWithResponses, format string) error {
			return run(cmd.Context(), server, format, cmd.OutOrStdout())
		})
	}

	return cmd
}

// Run writes public metadata from the server.
func Run(
	ctx context.Context,
	server *auth.ClientWithResponses,
	format string,
	out io.Writer,
) error {
	records, err := tokens.Read(ctx, server)
	if err != nil {
		return err
	}

	if format == cli.ModeJSON {
		return errors.Join(cli.WriteJSON(out, map[string]any{
			"schema_version": "v1", "tokens": records,
		}))
	}

	const padding = 2

	table := tabwriter.NewWriter(out, 0, 0, padding, ' ', 0)
	_, _ = fmt.Fprintln(table, "ID\tEXPIRES\tUSED BY\tCOMPUTER")

	for _, row := range records {
		session, computer := "-", "-"
		if row.UsedBy != nil {
			session, computer = row.UsedBy.SessionID, cli.Escape(row.UsedBy.Computer)
		}

		_, _ = fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", row.Id, row.ExpiresAt, session, computer)
	}

	return errors.Join(table.Flush())
}
