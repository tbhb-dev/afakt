// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package delete ends a sign-in on the server.
package delete

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/client"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/sessions"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/sdk/go/auth"
)

var errID = errors.New("give the ID of a sign-in from the sign-in list")

// Request identifies the sign-in and whether to preview deletion.
type Request struct {
	ID     string
	DryRun bool
	Out    io.Writer
}

// Runner ends a sign-in or previews ending it.
type Runner func(context.Context, *auth.ClientWithResponses, Request) error

// NewCmdDelete constructs the sign-in delete command.
func NewCmdDelete(opts client.Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "delete ID", "End a sign-in"
	cmd.Long = cmd.Short + " immediately. Preview the deletion with --dry-run.\n\n" +
		"Exit status is 0 on success or help, 1 on failure, and 2 on interrupt."
	cmd.Example = "  afakt auth delete ID --dry-run\n  afakt auth delete ID"
	cmd.Args = cli.WrapArgs(cobra.ExactArgs(1))
	dryRun := cmd.Flags().Bool("dry-run", false, "Preview the deletion")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if !client.SessionID(args[0]) {
			return cli.FlagErrorFunc(cmd, errID)
		}

		return opts.Run(cmd, func(server *auth.ClientWithResponses, _ string) error {
			return run(cmd.Context(), server, Request{
				ID: args[0], DryRun: *dryRun, Out: cmd.OutOrStdout(),
			})
		})
	}

	return cmd
}

// Run previews ending the sign-in or asks the server to end it at once.
func Run(ctx context.Context, server *auth.ClientWithResponses, request Request) error {
	if request.DryRun {
		return preview(ctx, server, request)
	}

	response, err := server.DeleteAuthSessionWithResponse(ctx, request.ID)
	if err != nil {
		return client.Failure(err)
	}

	if response.StatusCode() != http.StatusNoContent {
		return client.AnswerError()
	}

	_, err = fmt.Fprintf(request.Out, "Ended sign-in %s.\n", request.ID)

	return errors.Join(err)
}

func preview(ctx context.Context, server *auth.ClientWithResponses, request Request) error {
	records, err := sessions.Read(ctx, server)
	if err != nil {
		return err
	}

	found := slices.ContainsFunc(
		records,
		func(record auth.AuthSession) bool { return record.Id == request.ID },
	)
	if !found {
		return cli.NewCodeError("not-found", "No sign-in has this ID.")
	}

	_, err = fmt.Fprintf(request.Out, "Would end sign-in %s.\n", request.ID)

	return errors.Join(err)
}
