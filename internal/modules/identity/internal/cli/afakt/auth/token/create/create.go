// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package create issues a one-time sign-in token.
package create

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/authclient"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/auth"
)

var pastedPattern = regexp.MustCompile(`^afakt_af_[A-Za-z0-9_-]+$`)

var errArguments = errors.New("this command takes no arguments")

// Options is what this command gets from its program.
type Options struct {
	Client       authclient.Options
	Invocation   func() string
	LoginProgram string
}

// Request is one new sign-in token.
type Request struct {
	Format, Invocation, LoginProgram string
	Out                              io.Writer
}

// Runner creates a sign-in token and writes it.
type Runner func(context.Context, *auth.ClientWithResponses, Request) error

// NewCmdCreate constructs the token create command.
func NewCmdCreate(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "create", "Create a one-time sign-in token"
	cmd.Long = cmd.Short + ". Use --plain to write only the string to paste.\n\n" +
		"Exit status is 0 on success or help, 1 on failure, and 2 on interrupt."
	cmd.Example = "  afakt auth token create\n  afakt auth token create --plain"
	cmd.Args = cli.WrapArgs(func(_ *cobra.Command, args []string) error {
		if len(args) != 0 {
			return errArguments
		}

		return nil
	})
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		return opts.Client.Run(cmd, func(server *auth.ClientWithResponses, format string) error {
			return run(cmd.Context(), server, Request{
				Format: format, Invocation: opts.Invocation(), LoginProgram: opts.LoginProgram,
				Out: cmd.OutOrStdout(),
			})
		})
	}

	return cmd
}

// Run asks once for a sign-in token and writes the result.
func Run(ctx context.Context, server *auth.ClientWithResponses, request Request) error {
	response, err := server.CreateAuthTokenWithResponse(ctx)
	if err != nil {
		return failed(request.Invocation, err)
	}

	created := response.JSON201
	if created == nil || !authclient.TokenID(created.Id) ||
		!pastedPattern.MatchString(created.Token) {
		return pending(request.Invocation, authclient.AnswerError())
	}

	_, err = time.Parse(time.RFC3339Nano, created.ExpiresAt)
	if err != nil {
		return pending(request.Invocation, authclient.AnswerError())
	}

	return writeToken(request, created)
}

func writeToken(request Request, created *auth.NewAuthToken) error {
	switch request.Format {
	case cli.ModeJSON:
		return errors.Join(cli.WriteJSON(request.Out, map[string]any{
			"schema_version": "v1", "id": created.Id, "expiresAt": created.ExpiresAt,
			"token": created.Token,
		}))
	case cli.ModePlain:
		_, err := fmt.Fprintln(request.Out, created.Token)

		return errors.Join(err)
	default:
		_, err := fmt.Fprintf(request.Out,
			"Run %s auth login on the other computer and paste the string at the hidden prompt.\n"+
				"It works once, for five minutes, and expires at %s.\n\n%s\n",
			request.LoginProgram, created.ExpiresAt, created.Token)

		return errors.Join(err)
	}
}

// uncertain is a creation that may have succeeded without delivering a usable string.
type uncertain struct {
	cause         error
	message, hint string
}

func (e *uncertain) Error() string { return e.message }
func (e *uncertain) Unwrap() error { return e.cause }
func (e *uncertain) Hint() string  { return e.hint }

func pending(invocation string, failure error) error {
	hint := invocation + " auth token list"
	message := failure.Error() + " A token may exist and will expire on its own. " +
		"Check with " + hint

	return &uncertain{cause: serverfailure.Restate(failure, message), message: message, hint: hint}
}

func failed(invocation string, err error) error {
	refused, answered := errors.AsType[*sdk.Error](err)
	switch {
	case answered && refused.Status == http.StatusConflict && refused.Problem.Code == "AFAPIOriginNotSet":
		return cli.NewCodeError(
			"af-api-origin-not-set",
			"Set server.af_api_origin on the afakt server.",
		)
	case errors.Is(err, sdk.ErrUnknownResult), serverfailure.Unreadable(err):
		return pending(invocation, authclient.Failure(err))
	default:
		return authclient.Failure(err)
	}
}
