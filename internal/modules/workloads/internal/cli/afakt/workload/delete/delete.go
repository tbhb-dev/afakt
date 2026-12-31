// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package delete deletes a workload and waits until its files are gone.
package delete

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	// limit is how long a command waits for a deletion. A stuck workload shouldn't
	// hold the person who wants to be rid of it any longer.
	limit = 15 * time.Second
	// pollInterval is the wait between two looks at the workload.
	pollInterval = 200 * time.Millisecond
)

// Reader reads one workload.
type Reader interface {
	GetWorkloadWithResponse(
		ctx context.Context, id workloads.WorkloadID, editors ...workloads.RequestEditorFn,
	) (*workloads.GetWorkloadResponse, error)
}

// Server is what the command asks the server.
type Server interface {
	Reader
	TerminateWorkloadWithResponse(
		ctx context.Context, id workloads.WorkloadID, editors ...workloads.RequestEditorFn,
	) (*workloads.TerminateWorkloadResponse, error)
}

// Options is what the command gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
}

// Request is one deletion.
type Request struct {
	ID    string
	Out   io.Writer
	Limit time.Duration // Zero waits for the usual time.
}

// Runner deletes a workload.
type Runner func(context.Context, Server, Request) error

// NewCmdDelete constructs the delete command.
func NewCmdDelete(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "delete ID", "Delete a workload and its data"
	cmd.Long = "Delete a workload's files and disks from its worker's computer. A running " +
		"workload is stopped first, without a grace period. This deletes the data in the " +
		"workload, and you can't undo it. The server keeps the workload's record and its " +
		"copy of the output.\n\n" +
		"The command waits until the files are gone. After 15 seconds, it says that the " +
		"removal goes on, and fails. It also fails if the workload's worker was removed " +
		"before it said that the files are gone.\n\n" +
		"Exit status: 0 on success or help, 1 on failure."
	cmd.Example = "  afakt workload delete ID"
	cmd.Args = cli.WrapArgs(cobra.ExactArgs(1))

	cmd.RunE = func(command *cobra.Command, args []string) error {
		mode, err := opts.Process.ReadOutput(opts.Output, command.OutOrStdout())
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		request := Request{ID: args[0], Out: command.OutOrStdout(), Limit: 0}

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

	server, err := workloads.NewClientWithResponses(client.URL(), workloads.WithHTTPClient(client))
	if err != nil {
		return fmt.Errorf("make the client of workloads: %w", err)
	}

	return run(ctx, server, request)
}

// Run asks the server to delete the workload, and waits until it has.
func Run(ctx context.Context, server Server, request Request) error {
	waiting, cancel := context.WithTimeout(ctx, within(request.Limit))
	defer cancel()

	response, err := server.TerminateWorkloadWithResponse(waiting, request.ID)
	if err != nil {
		return serverfailure.ServerError(err)
	}

	found := response.JSON200
	if found == nil {
		return serverfailure.AnswerError()
	}

	err = await(ctx, waiting, server, found.Id)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintf(request.Out, "%s (%s)\n", cli.Escape(found.Id),
		workloads.WorkloadStateTerminated)

	return errors.Join(err)
}

// Await waits until the server has deleted the workload with this ID, for at most
// wait, or for the usual time if wait is zero. It fails if files are left or may
// be, and if the removal still goes on by then. The end of ctx ends the wait.
func Await(ctx context.Context, server Reader, id string, wait time.Duration) error {
	waiting, cancel := context.WithTimeout(ctx, within(wait))
	defer cancel()

	return await(ctx, waiting, server, id)
}

func within(wait time.Duration) time.Duration {
	if wait <= 0 {
		return limit
	}

	return wait
}

// await looks at the workload until waiting ends. ctx is the caller's own, whose
// end ends waiting too, and is an interrupt rather than a slow removal.
func await(ctx, waiting context.Context, server Reader, workloadID string) error {
	// ast-grep-ignore: fault-handling-003 -- Only waits for the server's deletion, up to the limit.
	for {
		// A server that restarts doesn't answer for a while, so a failed look is no news.
		response, err := server.GetWorkloadWithResponse(waiting, workloadID)
		if err == nil && response.JSON200 != nil {
			switch found := response.JSON200; {
			case found.UnconfirmedWorkerID != nil:
				return &unconfirmedError{id: workloadID, worker: *found.UnconfirmedWorkerID}
			case found.State == workloads.WorkloadStateTerminated:
				return nil
			case found.FilesLeft != nil:
				return &filesError{id: workloadID, left: *found.FilesLeft}
			}
		}

		select {
		case <-waiting.Done():
			if ctx.Err() != nil {
				return errors.Join(context.Cause(ctx))
			}

			return &ongoingError{id: workloadID}
		case <-time.After(pollInterval):
		}
	}
}

// filesError is a deletion that left files.
type filesError struct {
	id   string
	left workloads.WorkloadFilesLeft
}

func (e *filesError) Error() string {
	return fmt.Sprintf("delete workload %q: workload stopped, but not all its files were "+
		"deleted: %s is still there: %s: fix that, and run 'afakt-next workload delete %s'",
		e.id, cli.Escape(e.left.Path), cli.Escape(e.left.Reason), cli.Escape(e.id))
}

// unconfirmedError is a workload whose worker was removed before it said that the
// files are gone. No later try can tell, because the server takes nothing from a
// removed worker.
type unconfirmedError struct{ id, worker string }

func (e *unconfirmedError) Error() string {
	return fmt.Sprintf("delete workload %q: worker %s was removed before it said that "+
		"the files are gone, so they may still be on its computer",
		e.id, cli.Escape(e.worker))
}

// ongoingError is a deletion that the server hasn't finished yet.
type ongoingError struct{ id string }

func (e *ongoingError) Error() string {
	return fmt.Sprintf("workload %q isn't deleted yet: the removal goes on until the "+
		"server has the output", e.id)
}

// Hint is the command that shows how far the deletion is.
func (e *ongoingError) Hint() string { return "afakt-next workload view " + cli.Escape(e.id) }
