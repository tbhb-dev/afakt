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
	deletecmd "go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/delete"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/list"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/logs"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/run"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/stop"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/view"
	"go.tbhb.dev/afakt/internal/platform/cli"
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
		}, run.Run),
		stop.NewCmdStop(stop.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
		}, stop.Run),
		deletecmd.NewCmdDelete(deletecmd.Options{
			Client: opts.Client, Process: opts.Process, Output: opts.Output,
		}, deletecmd.Run),
	)

	return cmd
}

func runOps() run.Operations {
	return run.Operations{
		CheckArgs: create.CheckArgs,
		BindFlags: bindRunFlags,
		Create: func(
			ctx context.Context, server run.Server, spec run.Spec,
		) (*workloads.Workload, error) {
			return create.Create(ctx, server, create.Request{
				Image:           spec.Image,
				VCPUs:           spec.VCPUs,
				Memory:          spec.Memory,
				LLMProfile:      spec.LLMProfile,
				GitHubToken:     spec.GitHubToken,
				Command:         spec.Command,
				StdinContent:    spec.StdinContent,
				DeleteWhenEnded: spec.Remove,
				Format:          "",
				Out:             nil,
			})
		},
		AwaitDeleted: func(ctx context.Context, server run.Server, workloadID string) error {
			return deletecmd.Await(ctx, server, workloadID, 0)
		},
		Screen: logs.Screen,
		Follow: func(
			ctx context.Context, server run.Server, workloadID, instanceID string,
			pollInterval time.Duration, out, errOut io.Writer,
		) error {
			return logs.Follow(ctx, server, workloadID, instanceID, logs.Request{
				ID:           workloadID,
				Follow:       true,
				PollInterval: pollInterval,
				Out:          out,
				ErrOut:       errOut,
			})
		},
		ReadInstance: func(
			ctx context.Context, server run.Server, workloadID, instanceID string,
		) (*workloads.WorkloadInstance, error) {
			return view.ReadInstance(ctx, server, workloadID, instanceID)
		},
		StopInstance: func(
			ctx context.Context, server run.Server, workloadID, instanceID string,
		) (*workloads.WorkloadInstance, error) {
			return stop.Instance(ctx, server, workloadID, instanceID)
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
			Image:        req.Image,
			VCPUs:        req.VCPUs,
			Memory:       req.Memory,
			LLMProfile:   req.LLMProfile,
			GitHubToken:  req.GitHubToken,
			Command:      append([]string{}, args...),
			Remove:       false,
			StdinContent: nil,
		}, nil
	}
}
