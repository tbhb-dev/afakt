// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package delete ends a worker token that nobody has used.
package delete

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	"go.tbhb.dev/afakt/internal/platform/cli/shellword"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workers"
)

// maxID is the longest ID that the API takes. A pasted string or a join token is longer.
const maxID = 64

const codeUsed = "worker-token-used"

// errID doesn't repeat the argument, which can be a pasted token.
var errID = errors.New("that isn't the ID of a worker token, which is much shorter")

// Server is what the command asks the server.
type Server interface {
	DeleteWorkerTokenWithResponse(
		ctx context.Context, id workers.WorkerTokenID, editors ...workers.RequestEditorFn,
	) (*workers.DeleteWorkerTokenResponse, error)
	ListWorkerTokensWithResponse(
		ctx context.Context, editors ...workers.RequestEditorFn,
	) (*workers.ListWorkerTokensResponse, error)
}

// Options is what the command gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
	// Invocation starts a recommended command line: the program and the server's socket.
	Invocation func() string
}

// Request is one token to delete.
type Request struct {
	ID, Invocation string
	DryRun         bool
	Out            io.Writer
}

// Runner deletes a token and says so.
type Runner func(context.Context, Server, Request) error

// NewCmdDelete constructs the delete command.
func NewCmdDelete(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "delete ID", "End a worker token that nobody has used"
	cmd.Long = "End a worker token that nobody has used. A worker that has joined with a " +
		"token stays until you remove that worker.\n\n" +
		"Exit status: 0 on success or help, 1 on failure, 2 on an interrupt."
	cmd.Example = "  afakt worker token delete ID\n  afakt worker token delete ID --dry-run"
	cmd.Args = cli.WrapArgs(cobra.ExactArgs(1))
	dryRun := cmd.Flags().Bool("dry-run", false,
		"Say what the command would delete, and change nothing")

	cmd.RunE = func(command *cobra.Command, args []string) error {
		if len(args[0]) > maxID {
			return cli.FlagErrorFunc(command, errID)
		}

		mode, err := opts.Process.ReadOutput(opts.Output, command.OutOrStdout())
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		request := Request{
			ID: args[0], Invocation: opts.Invocation(), DryRun: *dryRun, Out: command.OutOrStdout(),
		}

		err = opts.send(command.Context(), run, request)
		if err != nil {
			return &cli.ModeError{Err: err, Mode: mode.OutputMode}
		}

		return nil
	}

	return cmd
}

func (opts Options) send(ctx context.Context, run Runner, request Request) error {
	client, err := opts.Client()
	if err != nil {
		return errors.Join(err)
	}

	server, err := workers.NewClientWithResponses(client.URL(), workers.WithHTTPClient(client))
	if err != nil {
		return fmt.Errorf("make the client of workers: %w", err)
	}

	return run(ctx, server, request)
}

// Run deletes the token, or for a preview, says what that would do.
func Run(ctx context.Context, server Server, request Request) error {
	if request.DryRun {
		return preview(ctx, server, request)
	}

	response, err := server.DeleteWorkerTokenWithResponse(ctx, request.ID)
	if err != nil {
		return refused(ctx, server, request, serverfailure.ServerError(err))
	}

	if response.StatusCode() != http.StatusNoContent {
		return serverfailure.AnswerError()
	}

	_, err = fmt.Fprintf(request.Out, "Deleted worker token %s.\n", cli.Escape(request.ID))

	return errors.Join(err)
}

// preview reads the token's record, and ends as deleting it would.
func preview(ctx context.Context, server Server, request Request) error {
	record, found, err := find(ctx, server, request.ID)

	switch {
	case err != nil:
		return err
	case !found:
		return errors.Join(cli.NewCodeError("not-found", "no worker token has this ID"))
	case record.UsedBy != nil:
		return used(request.Invocation, *record.UsedBy)
	}

	_, err = fmt.Fprintf(request.Out, "Would delete worker token %s.\n", cli.Escape(request.ID))

	return errors.Join(err)
}

// refused adds the worker's ID to the refusal of a used token, which the server's
// answer doesn't have. Without the record, the refusal stays as it is.
func refused(ctx context.Context, server Server, request Request, failure error) error {
	if code, _ := cli.ErrorCode(failure); code != codeUsed {
		return failure
	}

	record, _, err := find(ctx, server, request.ID)
	if err != nil || record.UsedBy == nil {
		return failure
	}

	return used(request.Invocation, *record.UsedBy)
}

// find returns the record of a token, and whether the server has one with this ID.
func find(ctx context.Context, server Server, tokenID string) (workers.WorkerToken, bool, error) {
	var none workers.WorkerToken

	response, err := server.ListWorkerTokensWithResponse(ctx)
	if err != nil {
		return none, false, serverfailure.ServerError(err)
	}

	page := response.JSON200
	if page == nil {
		return none, false, serverfailure.AnswerError()
	}

	index := slices.IndexFunc(
		page.Tokens,
		func(one workers.WorkerToken) bool { return one.Id == tokenID },
	)
	if index < 0 {
		return none, false, nil
	}

	return page.Tokens[index], true, nil
}

// usedError is a token that a worker has joined with.
type usedError struct {
	coded   error
	command string
}

func (e *usedError) Error() string { return e.coded.Error() }
func (e *usedError) Unwrap() error { return e.coded }

// Hint is the command that ends the worker.
func (e *usedError) Hint() string { return e.command }

func used(invocation, workerID string) error {
	command := invocation + " worker remove " + shellword.Quote(cli.Escape(workerID))

	return &usedError{
		coded: cli.NewCodeError(codeUsed, "the worker "+cli.Escape(workerID)+
			" has joined with this token, so this command deleted nothing. "+
			"To end that worker, run: "+command),
		command: command,
	}
}
