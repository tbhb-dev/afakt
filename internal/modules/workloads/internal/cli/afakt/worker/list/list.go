// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package list shows the workers that the server knows.
package list

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/sdk/go/workers"
)

const (
	defaultLimit = 30
	cut          = "Showing %d of %d workers. Use --limit %d to show all.\n"
)

var errLimit = errors.New("--limit must be at least 1")

// Server is what the command asks the server.
type Server interface {
	// Workers returns the workers that nobody has removed, by name.
	Workers(ctx context.Context) ([]workers.Worker, error)
}

// Options is what the command gets from its program.
type Options struct {
	Connect func() (Server, error)
	Process cli.Process
	Output  *cli.OutputFlags
	Now     func() time.Time
}

// Request is one request for a listing.
type Request struct {
	Limit, Width int
	Format       string
	Out, Errors  io.Writer
	Now          func() time.Time
}

// Runner lists workers.
type Runner func(context.Context, Server, Request) error

// NewCmdList constructs the list command.
func NewCmdList(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "list", "List the workers"
	cmd.Long = "List the workers that the server on this computer knows from their reports, by " +
		"name. READY is true, false with the reason, or unknown after 30 seconds without a " +
		"report. SCHEDULING shows cordoned for a worker that takes no new workloads.\n\n" +
		"Exit status: 0 on success or help, 1 on failure, 2 on an interrupt."
	cmd.Example = "  afakt worker list\n  afakt worker list --json"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)

	limit := cmd.Flags().Int("limit", defaultLimit, "Show at most this many workers")

	cmd.RunE = func(command *cobra.Command, _ []string) error {
		if *limit < 1 {
			return cli.FlagErrorFunc(command, errLimit)
		}

		mode, err := opts.Process.ReadOutput(opts.Output, command.OutOrStdout())
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		err = opts.send(command.Context(), run, Request{
			Limit: *limit, Width: mode.Width, Format: mode.Format,
			Out: command.OutOrStdout(), Errors: command.ErrOrStderr(), Now: opts.Now,
		})
		if err != nil {
			return &cli.ModeError{Err: err, Mode: mode.OutputMode}
		}

		return nil
	}

	return cmd
}

func (opts Options) send(ctx context.Context, run Runner, request Request) error {
	server, err := opts.Connect()
	if err != nil {
		return errors.Join(err)
	}

	return run(ctx, server, request)
}

// Run writes the listing, and says on standard error when the limit cut it.
func Run(ctx context.Context, server Server, request Request) error {
	found, err := server.Workers(ctx)
	if err != nil {
		return errors.Join(err)
	}

	total := len(found)
	found = found[:min(total, request.Limit)]

	switch {
	case request.Format == cli.ModeJSON:
		// The API's answer, with the version of the command's output.
		err = cli.WriteJSON(request.Out, map[string]any{
			"schema_version": "v1", "workers": append([]workers.Worker{}, found...),
		})
	case total == 0:
		_, err = fmt.Fprintln(request.Errors, "No workers.")
	default:
		err = writeTable(request, found)
	}

	if err == nil && total > len(found) {
		_, err = fmt.Fprintf(request.Errors, cut, len(found), total, total)
	}

	return errors.Join(err)
}

// row is one worker in the table. Every text in it can come from a worker, so
// none of it reaches the terminal as it is.
func row(item workers.Worker, now time.Time) []string {
	ready := "unknown"

	for _, condition := range item.Status.Conditions {
		// The API writes True, and the table true.
		ready = cli.Escape(strings.ToLower(string(condition.Status)))
		if ready == "false" && condition.Reason != nil {
			ready += " (" + cli.Escape(*condition.Reason) + ")"
		}
	}

	scheduling := "-"
	if item.Spec.Unschedulable {
		scheduling = "cordoned"
	}

	var labels []string

	for _, name := range slices.Sorted(maps.Keys(item.Labels)) {
		if name != "os" && name != "architecture" { // They have columns of their own.
			labels = append(labels, cli.Escape(name)+"="+cli.Escape(item.Labels[name]))
		}
	}

	last := cli.Escape(item.Status.ReportedAt)

	reported, err := time.Parse(time.RFC3339, item.Status.ReportedAt)
	if err == nil {
		last = cli.Age(now.Sub(reported))
	}

	return []string{
		cli.Escape(item.Name), ready, scheduling, cli.Escape(item.Labels["os"]),
		cli.Escape(item.Labels["architecture"]), orDash(strings.Join(labels, ",")), last,
	}
}

func orDash(text string) string {
	if text == "" {
		return "-"
	}

	return text
}

func writeTable(request Request, found []workers.Worker) error {
	const gap, labels, least, mark = 2, 5, 8, "..."

	now := request.Now()
	rows := make([][]string, 1, 1+len(found))
	rows[0] = []string{"NAME", "READY", "SCHEDULING", "OS", "ARCH", "LABELS", "LAST REPORT"}

	for _, item := range found {
		rows = append(rows, row(item, now))
	}

	// Shorten only the labels to fit a terminal.
	room := request.Width - gap*(len(rows[0])-1)

	for column := range rows[0] {
		widest := 0
		for _, cells := range rows {
			widest = max(widest, len([]rune(cells[column])))
		}

		if column != labels {
			room -= widest
		}
	}

	table := tabwriter.NewWriter(request.Out, 0, 0, gap, ' ', 0)

	for _, cells := range rows {
		if text := []rune(cells[labels]); request.Width > 0 && len(text) > max(room, least) {
			cells[labels] = string(text[:max(room, least)-len(mark)]) + mark
		}

		_, err := fmt.Fprintln(table, strings.Join(cells, "\t"))
		if err != nil {
			return errors.Join(err)
		}
	}

	return errors.Join(table.Flush())
}
