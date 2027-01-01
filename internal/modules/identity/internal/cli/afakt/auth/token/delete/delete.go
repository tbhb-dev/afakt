// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package delete ends a sign-in token that nobody has used.
package delete

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/client"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/token/tokens"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/auth"
)

var errID = errors.New("give the ID of a sign-in token from the token list")

// Request identifies the sign-in token and whether to preview deletion.
type Request struct {
	ID, Invocation string
	DryRun         bool
	Out            io.Writer
}

// Runner deletes an unused token.
type Runner func(context.Context, *auth.ClientWithResponses, Request) error

// NewCmdDelete constructs the token delete command.
func NewCmdDelete(opts client.Options, invocation func() string, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "delete ID", "Delete an unused sign-in token"
	cmd.Long = cmd.Short + ". Preview the deletion with --dry-run.\n\n" +
		"Exit status is 0 on success or help, 1 on failure, and 2 on interrupt."
	cmd.Example = "  afakt auth token delete ID --dry-run\n  afakt auth token delete ID"
	cmd.Args = cli.WrapArgs(cobra.ExactArgs(1))
	dryRun := cmd.Flags().Bool("dry-run", false, "Preview the deletion")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if !client.TokenID(args[0]) {
			return cli.FlagErrorFunc(cmd, errID)
		}

		return opts.Run(cmd, func(server *auth.ClientWithResponses, _ string) error {
			return run(cmd.Context(), server, Request{
				ID: args[0], Invocation: invocation(), DryRun: *dryRun, Out: cmd.OutOrStdout(),
			})
		})
	}

	return cmd
}

// Run previews or deletes a token and identifies the sign-in if the token was used.
func Run(ctx context.Context, server *auth.ClientWithResponses, request Request) error {
	if request.DryRun {
		return preview(ctx, server, request)
	}

	response, err := server.DeleteAuthTokenWithResponse(ctx, request.ID)
	if err != nil {
		if wasUsed(err) {
			record, _ := tokens.Find(ctx, server, request.ID)

			return used(request.Invocation, record.UsedBy)
		}

		return client.Failure(err)
	}

	if response.StatusCode() != http.StatusNoContent {
		return client.AnswerError()
	}

	_, err = fmt.Fprintf(request.Out, "Deleted sign-in token %s.\n", request.ID)

	return errors.Join(err)
}

func preview(ctx context.Context, server *auth.ClientWithResponses, request Request) error {
	record, err := tokens.Find(ctx, server, request.ID)
	if err != nil {
		return err
	}

	if record.UsedBy != nil {
		return used(request.Invocation, record.UsedBy)
	}

	_, err = fmt.Fprintf(request.Out, "Would delete sign-in token %s.\n", request.ID)

	return errors.Join(err)
}

func wasUsed(err error) bool {
	refused, answered := errors.AsType[*sdk.Error](err)

	return answered && refused.Status == http.StatusConflict && refused.Problem.Code == "TokenUsed"
}

type usedError struct {
	cause error
	hint  string
}

func (e *usedError) Error() string { return e.cause.Error() }
func (e *usedError) Unwrap() error { return e.cause }
func (e *usedError) Hint() string  { return e.hint }

func used(invocation string, use *auth.AuthTokenUse) error {
	message := "Somebody already used this token."
	if use == nil {
		return cli.NewCodeError("token-used", message)
	}

	hint := invocation + " auth delete " + use.SessionID

	return &usedError{
		cause: cli.NewCodeError("token-used", message+" End the sign-in with "+hint),
		hint:  hint,
	}
}
