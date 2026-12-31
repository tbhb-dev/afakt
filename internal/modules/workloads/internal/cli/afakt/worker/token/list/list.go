// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package list shows the worker tokens that the server has.
package list

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workers"
)

const defaultLimit = 30

var (
	errLimit = errors.New("--limit must be at least 1")
	// errArguments doesn't repeat the argument, which can be a pasted token.
	errArguments = errors.New("this command takes no arguments")
)

// Server is what the command asks the server.
type Server interface {
	ListWorkerTokensWithResponse(
		ctx context.Context, editors ...workers.RequestEditorFn,
	) (*workers.ListWorkerTokensResponse, error)
}

// Options is what the command gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
}

// Request is one list request.
type Request struct {
	Limit       int
	Format      string
	Out, Errors io.Writer
}

// Runner reads and writes the tokens.
type Runner func(context.Context, Server, Request) error

// NewCmdList constructs the list command.
func NewCmdList(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "list", "List worker tokens"
	cmd.Long = "List worker tokens, newest first, with the worker that used each one. " +
		"The tokens themselves don't show.\n\n" +
		"Exit status: 0 on success or help, 1 on failure, 2 on an interrupt."
	cmd.Example = "  afakt worker token list\n  afakt worker token list --limit 100 --json"
	cmd.Args = cli.WrapArgs(noArguments)
	limit := cmd.Flags().Int("limit", defaultLimit, "Show at most this many worker tokens")

	cmd.RunE = func(command *cobra.Command, _ []string) error {
		if *limit < 1 {
			return cli.FlagErrorFunc(command, errLimit)
		}

		mode, err := opts.Process.ReadOutput(opts.Output, command.OutOrStdout())
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		request := Request{
			Limit: *limit, Format: mode.Format,
			Out: command.OutOrStdout(), Errors: command.ErrOrStderr(),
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

type record struct {
	token         workers.WorkerToken
	created, ends time.Time
}

// Run writes the newest tokens.
func Run(ctx context.Context, server Server, request Request) error {
	records, err := read(ctx, server)
	if err != nil {
		return err
	}

	total := len(records)
	records = records[:min(total, request.Limit)]

	if request.Format == cli.ModeJSON {
		tokens := make([]workers.WorkerToken, 0, len(records))
		for _, one := range records {
			tokens = append(tokens, one.token)
		}

		return errors.Join(cli.WriteJSON(request.Out,
			map[string]any{"schema_version": "v1", "tokens": tokens, "total": total}))
	}

	return writeText(request, records, total)
}

// read returns the tokens, newest first.
func read(ctx context.Context, server Server) ([]record, error) {
	response, err := server.ListWorkerTokensWithResponse(ctx)
	if err != nil {
		return nil, serverfailure.ServerError(err)
	}

	page := response.JSON200
	if page == nil {
		return nil, serverfailure.AnswerError()
	}

	records := make([]record, 0, len(page.Tokens))

	for _, token := range page.Tokens {
		created, errCreated := time.Parse(time.RFC3339Nano, token.CreatedAt)
		ends, errEnds := time.Parse(time.RFC3339Nano, token.ExpiresAt)

		if errCreated != nil || errEnds != nil {
			return nil, serverfailure.AnswerError()
		}

		records = append(records, record{token: token, created: created, ends: ends})
	}

	slices.SortStableFunc(records, func(a, b record) int { return b.created.Compare(a.created) })

	return records, nil
}

func writeText(request Request, records []record, total int) error {
	if total == 0 {
		_, err := fmt.Fprintln(request.Errors, "No worker tokens.")

		return errors.Join(err)
	}

	const padding = 2

	now := time.Now()
	table := tabwriter.NewWriter(request.Out, 0, 0, padding, ' ', 0)
	_, _ = fmt.Fprintln(table, "ID\tCREATED\tENDS\tUSED BY")

	for _, one := range records {
		usedBy := "-"
		if one.token.UsedBy != nil {
			usedBy = cli.Escape(*one.token.UsedBy)
		}

		_, _ = fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", cli.Escape(one.token.Id),
			cli.Age(now.Sub(one.created))+" ago", when(now, one.ends), usedBy)
	}

	err := table.Flush()
	if err != nil {
		return fmt.Errorf("write worker tokens: %w", err)
	}

	if total > len(records) {
		_, err = fmt.Fprintf(request.Errors,
			"Showing %d of %d worker tokens. Use --limit %d to show all.\n",
			len(records), total, total)
	}

	return errors.Join(err)
}

// when says how far from now a token's end is.
func when(now, ends time.Time) string {
	if ends.After(now) {
		return "in " + cli.Age(ends.Sub(now))
	}

	return cli.Age(now.Sub(ends)) + " ago"
}
