// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package cordon closes a worker to new workloads.
package cordon

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/sdk/go/workers"
)

// Server is what the command asks the server.
type Server interface {
	// Worker returns the worker with this name or ID, and the tag that a change needs.
	Worker(ctx context.Context, ref string) (workers.Worker, string, error)
	// CordonWorker closes it to new workloads or opens it, unless the tag has changed.
	CordonWorker(ctx context.Context, id, tag string, unschedulable bool) (workers.Worker, error)
}

// Options is what the command gets from its program.
type Options struct {
	Connect func() (Server, error)
}

// Request is one request to close a worker.
type Request struct {
	Name string // Its name or its ID.
	Out  io.Writer
}

// Runner closes a worker.
type Runner func(context.Context, Server, Request) error

// NewCmdCordon constructs the cordon command.
func NewCmdCordon(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "cordon NAME", "Close a worker to new workloads"
	cmd.Long = "Mark a worker on the server on this computer as taking no new workloads, " +
		"such as before you work on its computer. NAME is its name or its ID. What runs " +
		"there goes on, and a workload that the server already gave it still starts there. " +
		"The server gives it no new workload until afakt worker uncordon, so with no " +
		"other worker free, a new workload waits.\n\n" +
		"Exit status: 0 on success or help, 1 on failure, 2 on an interrupt."
	cmd.Example = "  afakt worker cordon studio"
	cmd.Args = cli.WrapArgs(cobra.ExactArgs(1))

	cmd.RunE = func(command *cobra.Command, args []string) error {
		server, err := opts.Connect()
		if err != nil {
			return errors.Join(err)
		}

		return run(command.Context(), server, Request{Name: args[0], Out: command.OutOrStdout()})
	}

	return cmd
}

// Run closes the worker, and says so.
func Run(ctx context.Context, server Server, request Request) error {
	which, err := closeWorker(ctx, server, request.Name)
	if err == nil {
		_, err = fmt.Fprintf(request.Out, "Cordoned %s.\n", which)
	}

	return errors.Join(err)
}

// closeWorker closes the worker that ref names, and returns how to call it in a message.
// It finds the worker once, and keeps to its ID, so that another worker that takes the
// name meanwhile stays as it is. After a change by somebody else, it reads the same ID
// again and tries once more.
func closeWorker(
	ctx context.Context, server Server, ref string,
) (string, error) {
	found, tag, err := server.Worker(ctx, ref)
	if err != nil {
		return "", errors.Join(err)
	}

	which := fmt.Sprintf("the worker %s (%s)",
		cli.Escape(found.Name), cli.Escape(found.Id))

	_, err = server.CordonWorker(ctx, found.Id, tag, true)
	if code, _ := cli.ErrorCode(err); code == "revision-mismatch" {
		_, tag, err = server.Worker(ctx, found.Id)
		if err == nil {
			_, err = server.CordonWorker(ctx, found.Id, tag, true)
		}
	}

	if code, _ := cli.ErrorCode(err); code == "worker-not-found" {
		return which, cli.NewCodeError(code, "Somebody else has removed "+which+
			" meanwhile, so this command changed nothing.")
	}

	return which, errors.Join(err)
}
