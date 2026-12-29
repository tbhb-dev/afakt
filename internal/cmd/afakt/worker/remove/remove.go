// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package remove removes a worker that doesn't come back.
package remove

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

// anew says what a removal means for a worker that isn't gone after all.
const anew = "A worker that still runs registers again, with a new ID and without the " +
	"labels that people gave it."

// Options is one request to remove a worker.
type Options struct {
	Name   string // Its name or its ID.
	DryRun bool
	Out    io.Writer
}

// Runner removes a worker.
type Runner func(context.Context, factory.ServerWorkers, Options) error

// NewCmdRemove constructs the remove command.
func NewCmdRemove(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "remove NAME", "Remove a worker that doesn't come back"
	cmd.Long = "Remove a worker from the server on this computer, such as one whose computer " +
		"is gone for good. Its name is free at once. NAME is its name or its ID.\n\n" + anew +
		"\n\nThe command asks no question. --dry-run shows which worker it would remove.\n\n" +
		"Exit status: 0 on success or help, 1 on failure, 2 on an interrupt."
	cmd.Example = "  afakt worker remove studio --dry-run\n  afakt worker remove studio"
	cmd.Args = cmdutil.WrapArgs(cobra.ExactArgs(1))
	dryRun := cmd.Flags().
		Bool("dry-run", false, "Show which worker it would remove, and change nothing")

	server := deps.Server
	cmd.RunE = func(command *cobra.Command, args []string) error {
		return run(command.Context(), server,
			Options{Name: args[0], DryRun: *dryRun, Out: command.OutOrStdout()})
	}

	return cmd
}

// Run finds the worker once, and keeps to its ID, so that another worker that takes the
// name meanwhile stays. After a change, it reads the same ID again and tries once more.
func Run(ctx context.Context, server factory.ServerWorkers, opts Options) error {
	found, tag, err := server.Worker(ctx, opts.Name)
	if err != nil {
		return errors.Join(err)
	}

	name := cmdutil.Escape(found.Name)
	which := fmt.Sprintf("the worker %s (%s, last report %s)", name,
		cmdutil.Escape(found.Id), cmdutil.Escape(found.Status.ReportedAt))

	held := heldBy(found)
	if opts.DryRun {
		return errors.Join(preview(opts, which, held))
	}

	err = server.DeleteWorker(ctx, found.Id, tag)
	if code, _ := cmdutil.ErrorCode(err); code == "revision-mismatch" {
		err = again(ctx, server, found.Id)
	}

	if code, _ := cmdutil.ErrorCode(err); code == "worker-not-found" {
		return errors.Join(cmdutil.NewCodeError(code, "Somebody else has removed "+which+
			" meanwhile, so this command removed nothing."))
	}

	if refused, has := errors.AsType[*worker.HasWorkloadsError](err); has {
		err = list(opts.Out, refused.Held)
		if err != nil {
			return errors.Join(err)
		}

		return errors.Join(cmdutil.NewCodeError("worker-has-workloads", "The server still has "+
			"workloads on "+which+", so this command removed nothing. Their disks are on "+
			"that computer."))
	}

	if err != nil {
		return errors.Join(err)
	}

	_, err = fmt.Fprintf(opts.Out, "Removed %s. %s\n", which, anew)

	return errors.Join(err)
}

// heldBy is what the view of a worker says that the server has on it.
func heldBy(found factory.Worker) worker.Held {
	var held worker.Held

	if found.Workloads == nil {
		return held
	}

	held.Total = found.Workloads.Total

	for _, item := range found.Workloads.Items {
		one := worker.HeldWorkload{ID: item.Id, Name: "", State: string(item.State)}
		if item.Name != nil {
			one.Name = *item.Name
		}

		held.Workloads = append(held.Workloads, one)
	}

	return held
}

// preview says what a removal would do, and changes nothing.
func preview(opts Options, which string, held worker.Held) error {
	if held.Total == 0 {
		_, err := fmt.Fprintf(opts.Out, "Would remove %s. %s\n", which, anew)

		return errors.Join(err)
	}

	err := list(opts.Out, held)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintf(opts.Out, "Would not remove %s, because the server still has these "+
		"workloads on it.\n", which)

	return errors.Join(err)
}

// list writes the workloads that the server has on a worker. Their names come
// from people, and no text reaches the terminal as it is.
func list(out io.Writer, held worker.Held) error {
	var text strings.Builder

	fmt.Fprintf(&text, "Workloads on the worker (%d):\n", held.Total)

	for _, one := range held.Workloads {
		fmt.Fprintf(&text, "  %s  %s  %s\n", cmdutil.Escape(one.ID),
			cmdutil.Escape(cmp.Or(one.Name, "-")), cmdutil.Escape(one.State))
	}

	if more := held.Total - len(held.Workloads); more > 0 {
		fmt.Fprintf(&text, "  and %d more\n", more)
	}

	_, err := io.WriteString(out, text.String())

	return errors.Join(err)
}

// again removes the worker with this ID as it is now.
func again(ctx context.Context, server factory.ServerWorkers, identifier string) error {
	_, tag, err := server.Worker(ctx, identifier)
	if err != nil {
		return errors.Join(err)
	}

	return errors.Join(server.DeleteWorker(ctx, identifier, tag))
}
