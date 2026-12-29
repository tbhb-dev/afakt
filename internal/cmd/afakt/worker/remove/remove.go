// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package remove removes a worker that doesn't come back.
package remove

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// anew says what a removal means for a worker that isn't gone after all.
const anew = "A worker that still runs registers again, with a new ID and without its " +
	"cordon and the labels that people gave it."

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

	if opts.DryRun {
		_, err = fmt.Fprintf(opts.Out, "Would remove %s. %s\n", which, anew)

		return errors.Join(err)
	}

	err = server.DeleteWorker(ctx, found.Id, tag)
	if code, _ := cmdutil.ErrorCode(err); code == "revision-mismatch" {
		err = again(ctx, server, found.Id)
	}

	if code, _ := cmdutil.ErrorCode(err); code == "worker-not-found" {
		return errors.Join(cmdutil.NewCodeError(code, "Somebody else has removed "+which+
			" meanwhile, so this command removed nothing."))
	}

	if err != nil {
		return errors.Join(err)
	}

	_, err = fmt.Fprintf(opts.Out, "Removed %s. %s\n", which, anew)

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
