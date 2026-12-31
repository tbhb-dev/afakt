// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package view shows one workload and its first instance.
package view

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

// InstanceReader reads one instance of a workload.
type InstanceReader interface {
	GetWorkloadInstanceWithResponse(
		ctx context.Context, id workloads.WorkloadID, instance workloads.InstanceID,
		editors ...workloads.RequestEditorFn,
	) (*workloads.GetWorkloadInstanceResponse, error)
}

// Server is what the command asks the server.
type Server interface {
	GetWorkloadWithResponse(
		ctx context.Context, id workloads.WorkloadID, editors ...workloads.RequestEditorFn,
	) (*workloads.GetWorkloadResponse, error)
	InstanceReader
}

// Options is what the command gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
}

// Request is one view request.
type Request struct {
	ID     string
	Format string
	Out    io.Writer
}

// Runner reads a workload and its first instance and writes the result.
type Runner func(context.Context, Server, Request) error

// NewCmdView constructs the view command.
func NewCmdView(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "view ID", "Show one workload"
	cmd.Long = "Show one workload and its first instance.\n\n" +
		"Exit status: 0 on success or help, 1 on failure."
	cmd.Example = "  afakt workload view ID"
	cmd.Args = cli.WrapArgs(cobra.ExactArgs(1))

	cmd.RunE = func(command *cobra.Command, args []string) error {
		mode, err := opts.Process.ReadOutput(opts.Output, command.OutOrStdout())
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		request := Request{
			ID:     args[0],
			Format: mode.Format,
			Out:    command.OutOrStdout(),
		}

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

// ReadInstance reads one instance of a workload.
func ReadInstance(
	ctx context.Context, server InstanceReader, workloadID, instanceID string,
) (*workloads.WorkloadInstance, error) {
	instanceResp, err := server.GetWorkloadInstanceWithResponse(ctx, workloadID, instanceID)
	if err != nil {
		return nil, serverfailure.ServerError(err)
	}

	instance := instanceResp.JSON200
	if instance == nil {
		return nil, serverfailure.AnswerError()
	}

	return instance, nil
}

// Run reads the workload and its first instance and writes them.
func Run(ctx context.Context, server Server, request Request) error {
	workloadResp, err := server.GetWorkloadWithResponse(ctx, request.ID)
	if err != nil {
		return serverfailure.ServerError(err)
	}

	found := workloadResp.JSON200
	if found == nil {
		return serverfailure.AnswerError()
	}

	instance, err := ReadInstance(ctx, server, found.Id, found.FirstInstanceID)
	if err != nil {
		return err
	}

	if request.Format == cli.ModeJSON {
		return errors.Join(cli.WriteJSON(request.Out, map[string]any{
			"schema_version": "v1",
			"workload":       found,
			"instance":       instance,
		}))
	}

	return writeText(request.Out, found, instance)
}

func writeText(
	out io.Writer,
	found *workloads.Workload,
	instance *workloads.WorkloadInstance,
) error {
	table := tabwriter.NewWriter(out, 0, 0, 1, ' ', 0)
	row := func(name, value string) { _, _ = fmt.Fprintf(table, "%s:\t%s\n", name, value) }

	row("ID", cli.Escape(found.Id))
	row("State", cli.Escape(string(found.State)))
	writeOptional(row, "Reason", found.Reason)
	row("First instance", cli.Escape(found.FirstInstanceID))
	row("Instance state", cli.Escape(string(instance.State)))
	writeInstanceStatus(row, instance)
	writeSpec(row, found.Spec)
	row("Stdout", cli.Escape(string(instance.Stdout)))
	row("Stderr", cli.Escape(string(instance.Stderr)))

	if instance.OutputMissing {
		row("Output missing", "yes")
	}

	return errors.Join(table.Flush())
}

func writeOptional(row func(string, string), label string, value *string) {
	if value != nil && *value != "" {
		row(label, cli.Escape(*value))
	}
}

func writeInstanceStatus(row func(string, string), instance *workloads.WorkloadInstance) {
	if instance.Outcome != nil && *instance.Outcome != "" {
		row("Outcome", cli.Escape(string(*instance.Outcome)))
	}

	if instance.ExitCode != nil {
		row("Exit status", strconv.Itoa(*instance.ExitCode))
	}

	if refusal := instance.Refusal; refusal != nil && refusal.Message != nil {
		row("Refused by "+cli.Escape(refusal.WorkerName), cli.Escape(*refusal.Message))
	}
}

func writeSpec(row func(string, string), spec workloads.WorkloadSpec) {
	if len(spec.Containers) > 0 {
		row("Image", cli.Escape(spec.Containers[0].Image))
	}

	row("Resources", fmt.Sprintf("%d vCPU, %s", spec.Resources.Vcpus,
		cli.Escape(spec.Resources.Memory)))

	if disks := spec.Resources.Disks; disks != nil {
		var sizes []string
		if disks.Workspace != nil {
			sizes = append(sizes, "workspace "+cli.Escape(*disks.Workspace))
		}

		if disks.Scratch != nil {
			sizes = append(sizes, "scratch "+cli.Escape(*disks.Scratch))
		}

		row("Disks", strings.Join(sizes, ", "))
	}

	if spec.LlmProfile != nil && *spec.LlmProfile != "" {
		row("LLM profile", cli.Escape(*spec.LlmProfile))
	} else {
		row("LLM profile", "none")
	}

	if spec.Credentials != nil && len(*spec.Credentials) > 0 {
		names := make([]string, 0, len(*spec.Credentials))
		for _, cred := range *spec.Credentials {
			secretName := cli.Escape(cred.GithubPersonalAccessToken.SecretName)
			names = append(names, cli.Escape(cred.Name)+"="+secretName)
		}

		row("Credentials", strings.Join(names, ", "))
	}
}
