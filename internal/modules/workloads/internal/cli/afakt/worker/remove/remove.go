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

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/sdk/go/workers"
)

// anew says what a removal means for a worker that isn't gone after all.
const anew = "A worker that still runs registers again, with a new ID and without its " +
	"cordon and the labels that people gave it."

const defaultLimit = 30

var errLimit = errors.New("--limit must be at least 1")

// Server is what the command asks the server.
type Server interface {
	// Worker returns the worker with this name or ID, and the tag that a change needs.
	Worker(ctx context.Context, ref string) (workers.Worker, string, error)
	// DeleteWorker removes the worker with this ID, unless its tag has changed. With
	// force, the server marks its workloads as lost.
	DeleteWorker(ctx context.Context, id, tag string, force bool) (workers.WorkerRemoval, error)
}

// Options is what the command gets from its program.
type Options struct {
	Connect func() (Server, error)
}

// Request is one request to remove a worker.
type Request struct {
	Name   string // Its name or its ID.
	DryRun bool
	Force  bool // Remove it with its workloads, which are then lost.
	Limit  int  // List at most this many workloads.
	Out    io.Writer
}

// Runner removes a worker.
type Runner func(context.Context, Server, Request) error

// NewCmdRemove constructs the remove command.
func NewCmdRemove(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "remove NAME", "Remove a worker that doesn't come back"
	cmd.Long = "Remove a worker from the server on this computer, such as one whose computer " +
		"is gone for good. Its name is free at once. NAME is its name or its ID.\n\n" + anew +
		"\n\nThe command lists the workloads that the server has on the worker, and removes " +
		"nothing. --force removes the worker all the same, and marks them as lost. Their " +
		"disks stay on its computer.\n\n" +
		"The command asks no question. --dry-run shows what it would do.\n\n" +
		"Exit status: 0 on success or help, 1 on failure, 2 on an interrupt."
	cmd.Example = "  afakt worker remove studio --dry-run\n  afakt worker remove studio"
	cmd.Args = cli.WrapArgs(cobra.ExactArgs(1))
	dryRun := cmd.Flags().
		Bool("dry-run", false, "Show what it would remove, and change nothing")
	force := cmd.Flags().Bool("force", false, "Remove the worker and mark its workloads as lost")
	limit := cmd.Flags().Int("limit", defaultLimit, "List at most this many workloads")

	cmd.RunE = func(command *cobra.Command, args []string) error {
		if *limit < 1 {
			return cli.FlagErrorFunc(command, errLimit)
		}

		server, err := opts.Connect()
		if err != nil {
			return errors.Join(err)
		}

		return run(command.Context(), server, Request{
			Name: args[0], DryRun: *dryRun, Force: *force, Limit: *limit,
			Out: command.OutOrStdout(),
		})
	}

	return cmd
}

// Run finds the worker once, and keeps to its ID, so that another worker that takes the
// name meanwhile stays. After a change, it reads the same ID again and tries once more.
func Run(ctx context.Context, server Server, request Request) error {
	found, tag, err := server.Worker(ctx, request.Name)
	if err != nil {
		return errors.Join(err)
	}

	name := cli.Escape(found.Name)
	which := fmt.Sprintf("the worker %s (%s, last report %s)", name,
		cli.Escape(found.Id), cli.Escape(found.Status.ReportedAt))

	var held workloads.Held

	if found.Workloads != nil {
		held = Held(*found.Workloads)
	}

	if request.DryRun {
		return errors.Join(preview(request, which, held))
	}

	removed, err := server.DeleteWorker(ctx, found.Id, tag, request.Force)
	if code, _ := cli.ErrorCode(err); code == "revision-mismatch" {
		removed, err = again(ctx, server, found.Id, request.Force)
	}

	if err != nil {
		return refused(request, which, err)
	}

	return done(request, which, name, removed)
}

// refused says why the server removed nothing.
func refused(request Request, which string, err error) error {
	if code, _ := cli.ErrorCode(err); code == "worker-not-found" {
		return errors.Join(cli.NewCodeError(code, "Somebody else has removed "+which+
			" meanwhile, so this command removed nothing."))
	}

	held, has := errors.AsType[*workloads.HasWorkloadsError](err)
	if !has {
		return errors.Join(err)
	}

	listing := list(request, held.Held)
	if listing != nil {
		return errors.Join(listing)
	}

	return errors.Join(cli.NewCodeError("worker-has-workloads", "The server still has "+
		"workloads on "+which+", so this command removed nothing. Their disks are on "+
		"that computer. --force removes the worker all the same, and marks them as lost."))
}

// done says what the server has removed, and what it lost with that.
func done(request Request, which, name string, removed workers.WorkerRemoval) error {
	_, err := fmt.Fprintf(request.Out, "Removed %s. %s\n", which, anew)
	if err != nil || removed.Workloads.Total == 0 {
		return errors.Join(err)
	}

	err = list(request, Held(removed.Workloads))
	if err != nil {
		return err
	}

	_, err = fmt.Fprintf(request.Out, "These workloads are now lost. Their disks are still on the "+
		"computer of %s, and afakt deleted no file there.\n", name)

	return errors.Join(err)
}

// Held turns the server's list of workloads into the module's, with the phases as the
// command writes them.
func Held(listed workers.WorkerWorkloads) workloads.Held {
	held := workloads.Held{Total: listed.Total, Workloads: nil}

	for _, item := range listed.Items {
		one := workloads.HeldWorkload{
			ID: item.Id, Name: "",
			Phase: workloads.WorkloadPhase(strings.ToLower(string(item.Status.Phase))),
		}
		if item.Name != nil {
			one.Name = *item.Name
		}

		held.Workloads = append(held.Workloads, one)
	}

	return held
}

// preview says what a removal would do, and changes nothing.
func preview(request Request, which string, held workloads.Held) error {
	if held.Total == 0 {
		_, err := fmt.Fprintf(request.Out, "Would remove %s. %s\n", which, anew)

		return errors.Join(err)
	}

	err := list(request, held)
	if err != nil {
		return err
	}

	says := "Would not remove %s, because the server still has these workloads on it. " +
		"--force removes it, and marks them as lost.\n"
	if request.Force {
		says = "Would remove %s and mark these workloads as lost. Their disks would stay on " +
			"its computer.\n"
	}

	_, err = fmt.Fprintf(request.Out, says, which)

	return errors.Join(err)
}

// list writes the workloads that the server has on a worker. Their names come
// from people, and no text reaches the terminal as it is.
func list(request Request, held workloads.Held) error {
	var text strings.Builder

	fmt.Fprintf(&text, "Workloads on the worker (%d):\n", held.Total)

	shown := held.Workloads[:min(len(held.Workloads), request.Limit)]
	for _, one := range shown {
		fmt.Fprintf(&text, "  %s  %s  %s\n", cli.Escape(one.ID),
			cli.Escape(cmp.Or(one.Name, "-")), cli.Escape(string(one.Phase)))
	}

	if len(shown) < held.Total {
		fmt.Fprintf(&text, "Showing %d of %d workloads. Use --limit %d to show all.\n",
			len(shown), held.Total, held.Total)
	}

	_, err := io.WriteString(request.Out, text.String())

	return errors.Join(err)
}

// again removes the worker with this ID as it is now.
func again(
	ctx context.Context, server Server, identifier string, force bool,
) (workers.WorkerRemoval, error) {
	_, tag, err := server.Worker(ctx, identifier)
	if err != nil {
		return workers.WorkerRemoval{}, errors.Join(err)
	}

	removed, err := server.DeleteWorker(ctx, identifier, tag, force)

	return removed, errors.Join(err)
}
