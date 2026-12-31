// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workload groups the workload commands.
package workload

import (
	"context"
	"io"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/create"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/list"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/logs"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/run"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/stop"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/view"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/signals"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

// Options is what the workload command group gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
}

// NewCmdWorkload builds the workload command group.
func NewCmdWorkload(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "workload", "Manage workloads"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		return c.Help()
	}
	cmd.AddCommand(
		create.NewCmdCreate(create.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
		}, create.Run),
		list.NewCmdList(list.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
		}, list.Run),
		view.NewCmdView(view.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
		}, view.Run),
		logs.NewCmdLogs(logs.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
		}, logs.Run),
		run.NewCmdRun(run.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output, Ops: runOps(),
			Subscribe: subscribe,
		}, run.Run),
		stop.NewCmdStop(stop.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
		}, stop.Run),
	)

	return cmd
}

// subscribe catches what reaches a run from the system it runs on.
func subscribe() (run.Signals, func()) {
	var driver signals.Driver

	interrupts, stop := driver.Interrupts()
	hangup, stopHangup, hangsUp := driver.Hangup(context.Background())

	caught := run.Signals{
		Interrupts: interrupts, Gone: nil, TerminateMeansGone: driver.TerminateMeansGone(),
	}
	// Without a SIGHUP to catch, as under nohup, nothing says so.
	if hangsUp {
		caught.Gone = hangup.Done()
	}

	return caught, func() {
		stopHangup()
		stop()
	}
}

func runOps() run.Operations {
	return run.Operations{
		CheckArgs: create.CheckArgs,
		BindFlags: bindRunFlags,
		Create: func(
			ctx context.Context, server run.Server, spec run.Spec,
		) (*workloads.Workload, error) {
			return create.Create(ctx, server, create.Request{
				Image:       spec.Image,
				VCPUs:       spec.VCPUs,
				Memory:      spec.Memory,
				LLMProfile:  spec.LLMProfile,
				GitHubToken: spec.GitHubToken,
				Command:     spec.Command,
				Attend:      true,
				Format:      "",
				Out:         nil,
			})
		},
		Screen: logs.Screen,
		Follow: func(
			ctx context.Context, server run.Server, workloadID, startID string,
			pollInterval time.Duration, out, errOut io.Writer,
		) error {
			return logs.Follow(ctx, server, workloadID, startID, logs.Request{
				ID:           workloadID,
				Follow:       true,
				PollInterval: pollInterval,
				Out:          out,
				ErrOut:       errOut,
			})
		},
		ReadStart: func(
			ctx context.Context, server run.Server, workloadID, startID string,
		) (*workloads.WorkloadStart, error) {
			return view.ReadStart(ctx, server, workloadID, startID)
		},
		StopStart: func(
			ctx context.Context, server run.Server, workloadID, startID string,
			body workloads.StopWorkloadStartJSONRequestBody,
		) error {
			_, err := stop.Start(ctx, server, workloadID, startID, body)

			return err
		},
		PollInterval: logs.DefaultPollInterval,
	}
}

func bindRunFlags(cmd *cobra.Command) func(*cobra.Command, []string) (run.Spec, error) {
	var req create.Request

	create.AddFlags(cmd, &req)

	return func(command *cobra.Command, args []string) (run.Spec, error) {
		err := create.CheckFlags(command, req)
		if err != nil {
			return run.Spec{}, err
		}

		return run.Spec{
			Image:       req.Image,
			VCPUs:       req.VCPUs,
			Memory:      req.Memory,
			LLMProfile:  req.LLMProfile,
			GitHubToken: req.GitHubToken,
			Command:     append([]string{}, args...),
		}, nil
	}
}
