// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package list shows the workloads recorded by the server.
package list

import (
	"context"
	"errors"
	"fmt"
	"io"
	"text/tabwriter"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	"go.tbhb.dev/afakt/internal/platform/cli/shellword"
	sdk "go.tbhb.dev/afakt/sdk/go"
	workloadapi "go.tbhb.dev/afakt/sdk/go/workloads"
)

var errLimit = fmt.Errorf("--limit must be between 1 and %d", workloads.MaxWorkloadListLimit)

// Server is the collection read used by the command.
type Server interface {
	ListWorkloadsWithResponse(
		ctx context.Context,
		params *workloadapi.ListWorkloadsParams,
		editors ...workloadapi.RequestEditorFn,
	) (
		*workloadapi.ListWorkloadsResponse, error,
	)
}

// Options is what the command gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
	Now     func() time.Time
}

// Request is one list request.
type Request struct {
	Limit, Width  int
	After, Format string
	Out, Errors   io.Writer
	Now           func() time.Time
}

// Runner reads and writes one page.
type Runner func(context.Context, Server, Request) error

// NewCmdList constructs the workload list command.
func NewCmdList(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "list", "List workloads"
	cmd.Long = "List workloads, newest first, including workloads that have finished.\n\n" +
		"Exit status: 0 on success or help, 1 on failure."
	cmd.Example = "  afakt-next workload list\n  afakt-next workload list --limit 10 --json"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	limit := cmd.Flags().
		Int("limit", workloads.WorkloadListLimit, "Show at most this many workloads")
	after := cmd.Flags().String("after", "", "Continue after this workload ID")

	cmd.RunE = func(command *cobra.Command, _ []string) error {
		if *limit < 1 || *limit > workloads.MaxWorkloadListLimit {
			return cli.FlagErrorFunc(command, errLimit)
		}

		mode, err := opts.Process.ReadOutput(opts.Output, command.OutOrStdout())
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		request := Request{
			Limit: *limit, Width: mode.Width, After: *after, Format: mode.Format,
			Out: command.OutOrStdout(), Errors: command.ErrOrStderr(), Now: opts.Now,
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

	server, err := workloadapi.NewClientWithResponses(
		client.URL(),
		workloadapi.WithHTTPClient(client),
	)
	if err != nil {
		return fmt.Errorf("make the client of workloads: %w", err)
	}

	return run(ctx, server, request)
}

type row struct {
	ID    string                           `json:"id"`
	Phase workloadapi.WorkloadSummaryPhase `json:"phase"`
	Image string                           `json:"image"`
	Age   string                           `json:"age"`
}

// Run writes one page and, for text output, explains how to continue.
func Run(ctx context.Context, server Server, request Request) error {
	params := &workloadapi.ListWorkloadsParams{Limit: &request.Limit, After: nil}
	if request.After != "" {
		params.After = &request.After
	}

	response, err := server.ListWorkloadsWithResponse(ctx, params)
	if err != nil {
		return serverfailure.ServerError(err)
	}

	page := response.JSON200
	if page == nil {
		return serverfailure.AnswerError()
	}

	now := request.Now()
	rows := make([]row, 0, len(page.Workloads))

	for _, item := range page.Workloads {
		created, err := time.Parse(time.RFC3339Nano, item.CreatedAt)
		if err != nil {
			return serverfailure.AnswerError()
		}

		rows = append(
			rows,
			row{ID: item.Id, Phase: item.Phase, Image: item.Image, Age: cli.Age(now.Sub(created))},
		)
	}

	if request.Format == cli.ModeJSON {
		result := map[string]any{"schema_version": "v1", "workloads": rows, "total": page.Total}
		if page.NextAfter != nil {
			result["next_after"] = *page.NextAfter
		}

		return errors.Join(cli.WriteJSON(request.Out, result))
	}

	return writeText(request, rows, page)
}

func writeText(request Request, rows []row, page *workloadapi.WorkloadPage) error {
	if len(rows) == 0 {
		_, err := fmt.Fprintln(request.Errors, "No workloads.")

		return errors.Join(err)
	}

	const padding = 2

	imageWidth := request.Width
	if imageWidth > 0 {
		imageWidth = availableImageWidth(rows, imageWidth, padding)
	}

	table := tabwriter.NewWriter(request.Out, 0, 0, padding, ' ', 0)
	_, _ = fmt.Fprintln(table, "ID\tPHASE\tIMAGE\tAGE")

	for _, item := range rows {
		image := cli.Escape(item.Image)
		if imageWidth > 0 && utf8.RuneCountInString(image) > imageWidth {
			const ellipsis = "..."

			image = string([]rune(image)[:imageWidth-len(ellipsis)]) + ellipsis
		}

		_, _ = fmt.Fprintf(table, "%s\t%s\t%s\t%s\n",
			cli.Escape(item.ID), cli.Escape(string(item.Phase)), image, item.Age)
	}

	err := table.Flush()
	if err != nil {
		return fmt.Errorf("write workloads: %w", err)
	}

	if page.NextAfter != nil {
		_, err := fmt.Fprintf(
			request.Errors,
			"Showing %d of %d workloads. Use --after %s to see the rest.\n",
			len(rows),
			page.Total,
			cli.Escape(shellword.Quote(*page.NextAfter)),
		)

		return errors.Join(err)
	}

	return nil
}

// availableImageWidth reserves room for the ID, phase, and age.
func availableImageWidth(rows []row, width, padding int) int {
	idWidth, phaseWidth, ageWidth := len("ID"), len("PHASE"), len("AGE")
	for _, item := range rows {
		idWidth = max(idWidth, utf8.RuneCountInString(cli.Escape(item.ID)))
		phaseWidth = max(phaseWidth, utf8.RuneCountInString(cli.Escape(string(item.Phase))))
		ageWidth = max(ageWidth, len(item.Age))
	}

	const gaps = 3

	return max(len("IMAGE"), width-idWidth-phaseWidth-ageWidth-gaps*padding)
}
