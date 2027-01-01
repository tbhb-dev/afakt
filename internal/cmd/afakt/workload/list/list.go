// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package list shows the local workloads.
package list

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	defaultLimit = 30
	cut          = "Showing %d of %d workloads. Use --limit %d to show all.\n"
)

var (
	errQuiet = errors.New("--quiet prints only IDs: leave out --json, --plain and --format")
	errLimit = errors.New("--limit must be at least 1")
)

// Options is one request for a listing.
type Options struct {
	Quiet       bool
	Limit       int
	Output      factory.ReadOutput
	Out, Errors io.Writer
	Now         func() time.Time
}

// Runner lists workloads.
type Runner func(context.Context, factory.LocalWorkloads, Options) error

// NewCmdList constructs the list command.
func NewCmdList(deps factory.Factory, now func() time.Time, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "list", "List workloads"
	cmd.Long = "List the local workloads, newest first. An exited workload is one whose main " +
		"process has ended. A lost workload is one whose supervisor ended first. The disks of " +
		"both remain until you delete them.\n\n" +
		"LLM PROFILE shows the saved provider and name, even if the server is down or " +
		"the profile was deleted. Workloads started without a profile show - in the table " +
		"and omit llm_profile in JSON.\n\n" +
		"Exit status: 0 on success or help, 1 on failure."
	cmd.Example = "  afakt workload list --local\n  afakt workload list --local -q"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	factory.RequireLocal(cmd)

	quiet := cmd.Flags().BoolP("quiet", "q", false, "Print only the IDs, one on each line")
	limit := cmd.Flags().Int("limit", defaultLimit, "Show at most this many workloads")
	output := cmdutil.RegisterOutputFlags(cmd)

	local := deps.LocalWorkloads
	cmd.RunE = func(command *cobra.Command, _ []string) error {
		flags := command.Flags()
		if *quiet && (flags.Changed("json") || flags.Changed("plain") || flags.Changed("format")) {
			return cmdutil.FlagErrorFunc(command, errQuiet)
		}

		if *limit < 1 {
			return cmdutil.FlagErrorFunc(command, errLimit)
		}

		mode, err := deps.ReadOutput(output, command.OutOrStdout())
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		err = run(command.Context(), local, Options{
			Quiet: *quiet, Limit: *limit, Output: mode,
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
func Run(ctx context.Context, local factory.LocalWorkloads, opts Options) error {
	found, err := local.List(ctx)
	if err != nil {
		return errors.Join(err)
	}

	total := len(found)
	found = found[:min(total, opts.Limit)]

	switch {
	case opts.Quiet:
		err = writeIDs(opts.Out, found)
	case opts.Output.Format == cmdutil.ModeJSON:
		err = cmdutil.WriteJSON(opts.Out, struct {
			SchemaVersion string           `json:"schema_version"` //nolint:tagliatelle // CLI schema.
			Workloads     []workload.Local `json:"workloads"`
		}{"v1", append([]workload.Local{}, found...)})
	case total == 0:
		_, err = fmt.Fprintln(opts.Errors, "No local workloads.")
	default:
		err = writeTable(opts, found)
	}

	if err == nil && total > len(found) {
		_, err = fmt.Fprintf(opts.Errors, cut, len(found), total, total)
	}

	return errors.Join(err)
}

func writeIDs(out io.Writer, found []workload.Local) error {
	for _, item := range found {
		_, err := fmt.Fprintln(out, cmdutil.Escape(item.ID))
		if err != nil {
			return errors.Join(err)
		}
	}

	return nil
}

func exitStatus(item workload.Local) string {
	switch {
	case item.ExitCode != nil:
		return strconv.Itoa(*item.ExitCode)
	case item.State == workload.LocalLost:
		return "unknown"
	}

	return "-"
}

func writeTable(opts Options, found []workload.Local) error {
	const gap, image, least, mark = 2, 3, 8, "..."

	now := opts.Now()
	rows := make([][]string, 1, 1+len(found))
	rows[0] = []string{"ID", "STATE", "EXIT", "IMAGE", "LLM PROFILE", "AGE"}

	for _, item := range found {
		rows = append(rows, []string{
			cmdutil.Escape(item.ID), string(item.State), exitStatus(item),
			cmdutil.Escape(item.Image),
			cmp.Or(cmdutil.Escape(item.LLMProfile), "-"),
			cmdutil.Age(now.Sub(item.CreatedAt)),
		})
	}

	// Shorten only the image to fit a terminal.
	room := opts.Output.Width - gap*(len(rows[0])-1)

	for column := range rows[0] {
		widest := 0
		for _, row := range rows {
			widest = max(widest, len([]rune(row[column])))
		}

		if column != image {
			room -= widest
		}
	}

	table := tabwriter.NewWriter(opts.Out, 0, 0, gap, ' ', 0)

	for _, row := range rows {
		if name := []rune(row[image]); opts.Output.Width > 0 && len(name) > max(room, least) {
			row[image] = string(name[:max(room, least)-len(mark)]) + mark
		}

		_, err := fmt.Fprintln(table, strings.Join(row, "\t"))
		if err != nil {
			return errors.Join(err)
		}
	}

	return errors.Join(table.Flush())
}
