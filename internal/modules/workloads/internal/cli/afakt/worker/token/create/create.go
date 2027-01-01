// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package create makes a worker token, and prints the command that joins a worker with it.
package create

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workers"
)

var (
	// pastedPattern is a string that each shell takes as it is, so the printed command
	// gets to the worker unchanged and runs nothing else.
	pastedPattern = regexp.MustCompile(`^afakt_wt_[A-Za-z0-9_-]+$`)

	// errArguments doesn't repeat the argument, which can be a pasted token.
	errArguments = errors.New("this command takes no arguments")
)

// Server is what the command asks the server.
type Server interface {
	CreateWorkerTokenWithResponse(
		ctx context.Context, editors ...workers.RequestEditorFn,
	) (*workers.CreateWorkerTokenResponse, error)
}

// Options is what the command gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
	Program string // What a person types to run this program.
	// Invocation starts a recommended command line: the program and the server's socket.
	Invocation func() string
}

// Request is one new token.
type Request struct {
	Program    string // Of the command for the worker's computer.
	Invocation string // Of a command for this computer.
	Format     string
	TokenOnly  bool
	Out        io.Writer
}

// Runner creates a token and writes it.
type Runner func(context.Context, Server, Request) error

// NewCmdCreate constructs the create command.
func NewCmdCreate(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "create", "Create a token that joins one worker"
	cmd.Long = "Create a token that joins one worker, and print the command to paste on the " +
		"worker's computer. The string in that command is a secret. It works once, and ends " +
		"by itself. Use --plain to write only the string.\n\n" +
		"Exit status: 0 on success or help, 1 on failure, 2 on an interrupt."
	cmd.Example = "  afakt worker token create\n  afakt worker token create --plain"
	cmd.Args = cli.WrapArgs(noArguments)

	cmd.RunE = func(command *cobra.Command, _ []string) error {
		mode, err := opts.Process.ReadOutput(opts.Output, command.OutOrStdout())
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		plain, _ := command.Flags().GetBool(cli.ModePlain)
		request := Request{
			Program: opts.Program, Invocation: opts.Invocation(), Format: mode.Format,
			TokenOnly: plain, Out: command.OutOrStdout(),
		}

		err = opts.send(command.Context(), run, request)
		if err != nil {
			return &cli.ModeError{Err: err, Mode: mode.OutputMode}
		}

		return nil
	}

	return cmd
}

func noArguments(_ *cobra.Command, args []string) error {
	if len(args) > 0 {
		return errArguments
	}

	return nil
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

// Run creates the token and writes it. It asks once: after a lost answer, another try
// would leave a second token that works.
func Run(ctx context.Context, server Server, request Request) error {
	response, err := server.CreateWorkerTokenWithResponse(ctx)
	if err != nil {
		return failed(request.Invocation, err)
	}

	created := response.JSON201
	if created == nil || !pastedPattern.MatchString(created.Token) {
		return unread(request.Invocation)
	}

	life, ok := lifetime(created)
	if !ok {
		return unread(request.Invocation)
	}

	if request.Format == cli.ModeJSON {
		return errors.Join(cli.WriteJSON(request.Out, map[string]any{
			"schema_version": "v1",
			"id":             created.Id,
			"expiresAt":      created.ExpiresAt,
			"token":          created.Token,
		}))
	}

	if request.TokenOnly {
		_, err = fmt.Fprintln(request.Out, created.Token)

		return errors.Join(err)
	}

	_, err = fmt.Fprintf(request.Out,
		"Run this on the worker's computer within %s. It works once.\n"+
			"Replace FOLDER with the folder that the worker there runs with; "+
			"the worker has to be running already.\n\n"+
			"  echo %s | %s worker join - --data-dir FOLDER\n",
		within(life), created.Token, request.Program)

	return errors.Join(err)
}

// lifetime is how long the token works, by the server's clock.
func lifetime(created *workers.NewWorkerToken) (time.Duration, bool) {
	from, errFrom := time.Parse(time.RFC3339Nano, created.CreatedAt)
	until, errUntil := time.Parse(time.RFC3339Nano, created.ExpiresAt)
	life := until.Sub(from).Round(time.Second)

	return life, errFrom == nil && errUntil == nil && life > 0
}

// within writes a lifetime in whole minutes, and never as more than it is.
func within(life time.Duration) string {
	count, unit := int(life/time.Minute), "minute"
	if count == 0 {
		count, unit = int(life/time.Second), "second"
	}

	return fmt.Sprintf("%d %s", count, cli.Plural(count, unit))
}

// mayExistError is a request that can have created a token, whose string nobody got.
type mayExistError struct {
	cause            error
	message, command string
}

func (e *mayExistError) Error() string { return e.message }
func (e *mayExistError) Unwrap() error { return e.cause }

// Hint is the command that shows whether the token exists.
func (e *mayExistError) Hint() string { return e.command }

func doubt(invocation, what string, cause func(message string) error) error {
	command := invocation + " worker token list"
	message := what + ", so a token may exist. It ends by itself. " +
		"This command didn't try again. To see the tokens, run: " + command

	return &mayExistError{cause: cause(message), message: message, command: command}
}

// failed reports a request for a token that didn't end with an answer.
func failed(invocation string, err error) error {
	switch {
	case errors.Is(err, sdk.ErrUnknownResult):
		// Restate leaves an interrupt as it is, so that one still ends with status 2.
		return doubt(invocation, "the server's answer didn't arrive",
			func(message string) error {
				return serverfailure.Restate(serverfailure.ServerError(err), message)
			})
	case serverfailure.Unreadable(err):
		return unread(invocation)
	default:
		return serverfailure.ServerError(err)
	}
}

// unread reports an answer that came and that this program can't use. It says nothing
// of what's in the answer, which can have the string.
func unread(invocation string) error {
	return doubt(invocation, "this afakt can't read the server's answer",
		func(message string) error {
			return serverfailure.Restate(serverfailure.AnswerError(), message)
		})
}
