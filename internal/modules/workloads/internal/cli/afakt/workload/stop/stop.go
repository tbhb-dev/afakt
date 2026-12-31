// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package stop stops a workload's first start.
package stop

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

// Server is what the command asks the server.
type Server interface {
	GetWorkloadWithResponse(
		ctx context.Context, id workloads.WorkloadID, editors ...workloads.RequestEditorFn,
	) (*workloads.GetWorkloadResponse, error)
	StopWorkloadStartWithResponse(
		ctx context.Context, id workloads.WorkloadID, start workloads.StartID,
		body workloads.StopWorkloadStartJSONRequestBody, editors ...workloads.RequestEditorFn,
	) (*workloads.StopWorkloadStartResponse, error)
}

// Options is what the command gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
}

// Request is one stop request.
type Request struct {
	ID  string
	Out io.Writer
}

// Runner stops the workload's first start and reports its state.
type Runner func(context.Context, Server, Request) error

// NewCmdStop constructs the stop command.
func NewCmdStop(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "stop ID", "Stop a workload"
	cmd.Long = "Stop a workload's first start.\n\n" +
		"Exit status: 0 on success or help, 1 on failure."
	cmd.Example = "  afakt workload stop ID"
	cmd.Args = cli.WrapArgs(cobra.ExactArgs(1))

	cmd.RunE = func(command *cobra.Command, args []string) error {
		mode, err := opts.Process.ReadOutput(opts.Output, command.OutOrStdout())
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		request := Request{ID: args[0], Out: command.OutOrStdout()}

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

// Run stops the workload's first start.
func Run(ctx context.Context, server Server, request Request) error {
	workloadResp, err := server.GetWorkloadWithResponse(ctx, request.ID)
	if err != nil {
		return serverfailure.ServerError(err)
	}

	found := workloadResp.JSON200
	if found == nil {
		return serverfailure.AnswerError()
	}

	stoppedResp, err := server.StopWorkloadStartWithResponse(
		ctx, found.Id, found.FirstStartID,
		workloads.StopWorkloadStartJSONRequestBody{TerminationGrace: nil},
	)
	if err != nil {
		return serverfailure.ServerError(err)
	}

	stopped := stoppedResp.JSON200
	if stopped == nil {
		return serverfailure.AnswerError()
	}

	_, err = fmt.Fprintf(
		request.Out, "%s (%s)\n", cli.Escape(found.Id), cli.Escape(string(stopped.State)),
	)

	return errors.Join(err)
}
