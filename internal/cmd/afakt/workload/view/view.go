// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package view shows one local workload.
package view

import (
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

const unknown = "unknown"

// Options is one request to view a workload.
type Options struct {
	ID          string
	ShowCommand bool
	Output      factory.ReadOutput
	Out         io.Writer
}

// Runner shows a workload.
type Runner func(context.Context, factory.LocalWorkloads, Options) error

// NewCmdView constructs the view command.
func NewCmdView(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "view ID", "Show one workload"
	cmd.Long = "Show one local workload in detail: its state and why, its images, its disks, " +
		"its folder and its log. The command that it was created with may hold something private, " +
		"so it's hidden unless you add --show-command.\n\n" +
		"LLM profile shows the saved provider and name, even if the server is down or " +
		"the profile was deleted. It shows none if the workload started without a profile " +
		"and unknown if the boot record is unreadable. JSON omits llm_profile in both cases.\n\n" +
		"Exit status: 0 on success or help, 1 on failure."
	cmd.Example = "  afakt workload view --local ID\n  afakt workload view --local --show-command ID"
	cmd.Args = cmdutil.WrapArgs(cobra.ExactArgs(1))
	factory.RequireLocal(cmd)

	show := cmd.Flags().Bool("show-command", false, "Show the command, which may be private")
	output := cmdutil.RegisterOutputFlags(cmd)

	local := deps.LocalWorkloads
	cmd.RunE = func(command *cobra.Command, args []string) error {
		mode, err := deps.ReadOutput(output, command.OutOrStdout())
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		err = run(command.Context(), local, Options{
			ID: args[0], ShowCommand: *show, Output: mode, Out: command.OutOrStdout(),
		})
		if err != nil {
			return &cmdutil.ModeError{Err: err, Mode: mode.OutputMode}
		}

		return nil
	}

	return cmd
}

// Run writes what's known about the workload.
func Run(ctx context.Context, local factory.LocalWorkloads, opts Options) error {
	found, err := local.View(ctx, opts.ID)
	if err != nil {
		return errors.Join(err)
	}

	if !opts.ShowCommand {
		found.Command = nil
	}

	if opts.Output.Format == cmdutil.ModeJSON {
		return errors.Join(cmdutil.WriteJSON(opts.Out, struct {
			SchemaVersion string             `json:"schema_version"` //nolint:tagliatelle // CLI schema.
			Workload      workload.LocalView `json:"workload"`
		}{"v1", found}))
	}

	return writeText(opts.Out, found)
}

func writeText(out io.Writer, found workload.LocalView) error {
	table := tabwriter.NewWriter(out, 0, 0, 1, ' ', 0)
	row := func(name, value string) { _, _ = fmt.Fprintf(table, "%s:\t%s\n", name, value) }

	row("ID", cmdutil.Escape(found.ID))
	row("State", string(found.State))
	row("Why", why(found))

	if found.ExitCode != nil {
		row("Exit status", strconv.Itoa(*found.ExitCode))
	} else if found.State == workload.LocalExited || found.State == workload.LocalLost {
		row("Exit status", unknown)
	}

	created := unknown
	if !found.CreatedAt.IsZero() {
		created = found.CreatedAt.Format(time.RFC3339) + " (" +
			cmdutil.Age(time.Since(found.CreatedAt)) + " ago)"
	}

	image := found.Image
	if found.ImageDigest != "" {
		image += "@" + found.ImageDigest
	}

	row("Created", created)
	row("Image", orUnknown(image))
	row("VM image", orUnknown(found.VMImage))
	row("LLM profile", profileName(found))
	row("Command", commandLine(found))

	for _, disk := range found.Disks {
		row("Disk "+disk.Name, size(disk.UsedBytes)+" used of "+size(disk.SizeBytes))
	}

	row("Folder", cmdutil.Escape(found.Folder))
	row("Log", cmdutil.Escape(found.Log))

	for _, bad := range found.Damaged {
		row("Damaged", cmdutil.Escape(bad.Record)+": "+cmdutil.Escape(bad.Reason))
	}

	return errors.Join(table.Flush())
}

func why(found workload.LocalView) string {
	switch found.State {
	case workload.LocalRunning:
		return "its supervisor is there, and no exit of its main process is recorded"
	case workload.LocalExited:
		return "its main process has ended"
	case workload.LocalLost:
		return "its supervisor is gone, so its main process has ended. " +
			"Its disks stay, and only delete works: " +
			"afakt workload delete --local " + cmdutil.Escape(found.ID)
	case workload.LocalUnknown:
	}

	return "its records can't be read"
}

func orUnknown(value string) string {
	if value == "" {
		return unknown
	}

	return cmdutil.Escape(value)
}

func profileName(found workload.LocalView) string {
	for _, bad := range found.Damaged {
		if bad.Record == "spec" {
			return unknown
		}
	}

	if found.LLMProfile == "" {
		return "none"
	}

	return cmdutil.Escape(found.LLMProfile)
}

// commandLine quotes each argument, so that their ends show.
func commandLine(found workload.LocalView) string {
	switch {
	case found.HasCommand == nil:
		return unknown
	case !*found.HasCommand:
		return "none"
	case found.Command == nil:
		return "hidden: add --show-command to show it"
	}

	quoted := make([]string, len(found.Command))
	for i, arg := range found.Command {
		quoted[i] = strconv.Quote(arg)
	}

	return strings.Join(quoted, " ")
}

// size shows bytes in the largest binary unit that leaves at least one.
func size(bytes int64) string {
	const step = 1024

	if bytes < step {
		return fmt.Sprintf("%d B", bytes)
	}

	value, unit := float64(bytes)/step, 0
	for ; value >= step && unit < 2; unit++ {
		value /= step
	}

	return fmt.Sprintf("%.1f %s", value, []string{"KiB", "MiB", "GiB"}[unit])
}
