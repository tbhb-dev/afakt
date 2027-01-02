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

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

const (
	defaultLimit = 30
	cut          = "Showing %d of %d workers. Use --limit %d to show all.\n"
)

var errLimit = errors.New("--limit must be at least 1")

// Options is one request for a listing.
type Options struct {
	Limit       int
	Output      factory.ReadOutput
	Out, Errors io.Writer
	Now         func() time.Time
}

// Runner lists workers.
type Runner func(context.Context, factory.ServerWorkers, Options) error

// NewCmdList constructs the list command.
func NewCmdList(deps factory.Factory, now func() time.Time, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "list", "List the workers"
	cmd.Long = "List the workers that the server on this computer knows from their reports, by " +
		"name. READY is true, false with the reason, or unknown after 30 seconds without a " +
		"report. SCHEDULING shows cordoned for a worker that takes no new workloads.\n\n" +
		"Exit status: 0 on success or help, 1 on failure, 2 on an interrupt."
	cmd.Example = "  afakt worker list\n  afakt worker list --json"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)

	limit := cmd.Flags().Int("limit", defaultLimit, "Show at most this many workers")
	output := cmdutil.RegisterOutputFlags(cmd)

	server := deps.Server
	cmd.RunE = func(command *cobra.Command, _ []string) error {
		if *limit < 1 {
			return cmdutil.FlagErrorFunc(command, errLimit)
		}

		mode, err := deps.ReadOutput(output, command.OutOrStdout())
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		err = run(command.Context(), server, Options{
			Limit: *limit, Output: mode,
			Out: command.OutOrStdout(), Errors: command.ErrOrStderr(), Now: now,
		})
		if err != nil {
			return &cmdutil.ModeError{Err: err, Mode: mode.OutputMode}
		}

		return nil
	}

	return cmd
}

// Run writes the listing, and says on standard error when the limit cut it.
func Run(ctx context.Context, server factory.ServerWorkers, opts Options) error {
	found, err := server.Workers(ctx)
	if err != nil {
		return errors.Join(err)
	}

	total := len(found)
	found = found[:min(total, opts.Limit)]

	switch {
	case opts.Output.Format == cmdutil.ModeJSON:
		// The API's answer, with the version of the command's output.
		err = cmdutil.WriteJSON(opts.Out, map[string]any{
			"schema_version": "v1", "workers": append([]factory.Worker{}, found...),
		})
	case total == 0:
		_, err = fmt.Fprintln(opts.Errors, "No workers.")
	default:
		err = writeTable(opts, found)
	}

	if err == nil && total > len(found) {
		_, err = fmt.Fprintf(opts.Errors, cut, len(found), total, total)
	}

	return errors.Join(err)
}

// row is one worker in the table. Every text in it can come from a worker, so
// none of it reaches the terminal as it is.
func row(item factory.Worker, now time.Time) []string {
	ready := "unknown"

	for _, condition := range item.Status.Conditions {
		ready = cmdutil.Escape(string(condition.Status))
		if ready == "false" && condition.Reason != nil {
			ready += " (" + cmdutil.Escape(*condition.Reason) + ")"
		}
	}

	scheduling := "-"
	if item.Spec.Unschedulable {
		scheduling = "cordoned"
	}

	var labels []string

	for _, name := range slices.Sorted(maps.Keys(item.Labels)) {
		if name != "os" && name != "architecture" { // They have columns of their own.
			labels = append(labels, cmdutil.Escape(name)+"="+cmdutil.Escape(item.Labels[name]))
		}
	}

	last := cmdutil.Escape(item.Status.ReportedAt)

	reported, err := time.Parse(time.RFC3339, item.Status.ReportedAt)
	if err == nil {
		last = cmdutil.Age(now.Sub(reported))
	}

	return []string{
		cmdutil.Escape(item.Name), ready, scheduling, cmdutil.Escape(item.Labels["os"]),
		cmdutil.Escape(item.Labels["architecture"]), orDash(strings.Join(labels, ",")), last,
	}
}

func orDash(text string) string {
	if text == "" {
		return "-"
	}

	return text
}

func writeTable(opts Options, found []factory.Worker) error {
	const gap, labels, least, mark = 2, 5, 8, "..."

	now := opts.Now()
	rows := make([][]string, 1, 1+len(found))
	rows[0] = []string{"NAME", "READY", "SCHEDULING", "OS", "ARCH", "LABELS", "LAST REPORT"}

	for _, item := range found {
		rows = append(rows, row(item, now))
	}

	// Shorten only the labels to fit a terminal.
	room := opts.Output.Width - gap*(len(rows[0])-1)

	for column := range rows[0] {
		widest := 0
		for _, cells := range rows {
			widest = max(widest, len([]rune(cells[column])))
		}

		if column != labels {
			room -= widest
		}
	}

	table := tabwriter.NewWriter(opts.Out, 0, 0, gap, ' ', 0)

	for _, cells := range rows {
		if text := []rune(cells[labels]); opts.Output.Width > 0 && len(text) > max(room, least) {
			cells[labels] = string(text[:max(room, least)-len(mark)]) + mark
		}

		_, err := fmt.Fprintln(table, strings.Join(cells, "\t"))
		if err != nil {
			return errors.Join(err)
		}
	}

	return errors.Join(table.Flush())
}
