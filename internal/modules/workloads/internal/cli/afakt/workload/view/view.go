// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package view shows one workload and its first start.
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

// StartReader reads one start of a workload.
type StartReader interface {
	GetWorkloadStartWithResponse(
		ctx context.Context, id workloads.WorkloadID, start workloads.StartID,
		editors ...workloads.RequestEditorFn,
	) (*workloads.GetWorkloadStartResponse, error)
}

// Server is what the command asks the server.
type Server interface {
	GetWorkloadWithResponse(
		ctx context.Context, id workloads.WorkloadID, editors ...workloads.RequestEditorFn,
	) (*workloads.GetWorkloadResponse, error)
	StartReader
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

// Runner reads a workload and its first start and writes the result.
type Runner func(context.Context, Server, Request) error

// NewCmdView constructs the view command.
func NewCmdView(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "view ID", "Show one workload"
	cmd.Long = "Show one workload and its first start.\n\n" +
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

// ReadStart reads one start of a workload.
func ReadStart(
	ctx context.Context, server StartReader, workloadID, startID string,
) (*workloads.WorkloadStart, error) {
	startResp, err := server.GetWorkloadStartWithResponse(ctx, workloadID, startID)
	if err != nil {
		return nil, serverfailure.ServerError(err)
	}

	start := startResp.JSON200
	if start == nil {
		return nil, serverfailure.AnswerError()
	}

	return start, nil
}

// Run reads the workload and its first start and writes them.
func Run(ctx context.Context, server Server, request Request) error {
	workloadResp, err := server.GetWorkloadWithResponse(ctx, request.ID)
	if err != nil {
		return serverfailure.ServerError(err)
	}

	found := workloadResp.JSON200
	if found == nil {
		return serverfailure.AnswerError()
	}

	start, err := ReadStart(ctx, server, found.Id, found.FirstStartID)
	if err != nil {
		return err
	}

	if request.Format == cli.ModeJSON {
		return errors.Join(cli.WriteJSON(request.Out, map[string]any{
			"schema_version": "v1",
			"workload":       found,
			"start":          start,
		}))
	}

	return writeText(request.Out, found, start)
}

func writeText(out io.Writer, found *workloads.Workload, start *workloads.WorkloadStart) error {
	table := tabwriter.NewWriter(out, 0, 0, 1, ' ', 0)
	row := func(name, value string) { _, _ = fmt.Fprintf(table, "%s:\t%s\n", name, value) }

	row("ID", cli.Escape(found.Id))
	row("State", cli.Escape(string(found.State)))
	writeOptional(row, "Reason", found.Reason)
	row("First start", cli.Escape(found.FirstStartID))
	row("Start state", cli.Escape(string(start.State)))
	writeStartStatus(row, start)
	writeSpec(row, found.Spec)
	row("Stdout", cli.Escape(string(start.Stdout)))
	row("Stderr", cli.Escape(string(start.Stderr)))

	if start.OutputMissing {
		row("Output missing", "yes")
	}

	return errors.Join(table.Flush())
}

func writeOptional(row func(string, string), label string, value *string) {
	if value != nil && *value != "" {
		row(label, cli.Escape(*value))
	}
}

func writeStartStatus(row func(string, string), start *workloads.WorkloadStart) {
	if start.Outcome != nil && *start.Outcome != "" {
		row("Outcome", cli.Escape(string(*start.Outcome)))
	}

	if start.ExitCode != nil {
		row("Exit status", strconv.Itoa(*start.ExitCode))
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
