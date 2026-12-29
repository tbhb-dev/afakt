// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package uncordon opens a worker to new workloads again.
package uncordon

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// Options is one request to open a worker.
type Options struct {
	Name string // Its name or its ID.
	Out  io.Writer
}

// Runner opens a worker.
type Runner func(context.Context, factory.ServerWorkers, Options) error

// NewCmdUncordon constructs the uncordon command.
func NewCmdUncordon(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "uncordon NAME", "Open a worker to new workloads again"
	cmd.Long = "Let a worker on the server on this computer take new workloads again, after " +
		"afakt worker cordon. NAME is its name or its ID.\n\n" +
		"Exit status: 0 on success or help, 1 on failure, 2 on an interrupt."
	cmd.Example = "  afakt worker uncordon studio"
	cmd.Args = cmdutil.WrapArgs(cobra.ExactArgs(1))

	server := deps.Server
	cmd.RunE = func(command *cobra.Command, args []string) error {
		return run(command.Context(), server, Options{Name: args[0], Out: command.OutOrStdout()})
	}

	return cmd
}

// Run opens the worker, and says so.
func Run(ctx context.Context, server factory.ServerWorkers, opts Options) error {
	which, err := openWorker(ctx, server, opts.Name)
	if err == nil {
		_, err = fmt.Fprintf(opts.Out, "Uncordoned %s.\n", which)
	}

	return errors.Join(err)
}

// openWorker opens the worker that ref names, and returns how to call it in a message.
// It finds the worker once, and keeps to its ID, so that another worker that takes the
// name meanwhile stays as it is. After a change by somebody else, it reads the same ID
// again and tries once more.
func openWorker(
	ctx context.Context, server factory.ServerWorkers, ref string,
) (string, error) {
	found, tag, err := server.Worker(ctx, ref)
	if err != nil {
		return "", errors.Join(err)
	}

	which := fmt.Sprintf("the worker %s (%s)",
		cmdutil.Escape(found.Name), cmdutil.Escape(found.Id))

	_, err = server.CordonWorker(ctx, found.Id, tag, false)
	if code, _ := cmdutil.ErrorCode(err); code == "revision-mismatch" {
		_, tag, err = server.Worker(ctx, found.Id)
		if err == nil {
			_, err = server.CordonWorker(ctx, found.Id, tag, false)
		}
	}

	if code, _ := cmdutil.ErrorCode(err); code == "worker-not-found" {
		return which, cmdutil.NewCodeError(code, "Somebody else has removed "+which+
			" meanwhile, so this command changed nothing.")
	}

	return which, errors.Join(err)
}
