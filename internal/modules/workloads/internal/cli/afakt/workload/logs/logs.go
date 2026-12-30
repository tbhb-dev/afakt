// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package logs writes the output streams of a workload's first start.
package logs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	// maxChunk is the largest read the output endpoint permits.
	maxChunk = 1 << 20
	// defaultPollInterval is the wait between polls while following Open streams.
	defaultPollInterval = 200 * time.Millisecond
	// readLimit covers the server's 25-second store read and 30-second write deadline.
	readLimit = 35 * time.Second
)

// Server is what the command asks the server.
type Server interface {
	GetWorkloadWithResponse(
		ctx context.Context, id workloads.WorkloadID, editors ...workloads.RequestEditorFn,
	) (*workloads.GetWorkloadResponse, error)
	ReadWorkloadOutputWithResponse(
		ctx context.Context, id workloads.WorkloadID, start workloads.StartID,
		stream workloads.ReadWorkloadOutputParamsStream, params *workloads.ReadWorkloadOutputParams,
		editors ...workloads.RequestEditorFn,
	) (*workloads.ReadWorkloadOutputResponse, error)
}

// Options is what the command gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
}

// Request is one logs request.
type Request struct {
	ID           string
	Follow       bool
	PollInterval time.Duration
	Out, ErrOut  io.Writer
}

// Runner reads stdout and stderr of the workload's first start.
type Runner func(context.Context, Server, Request) error

// NewCmdLogs constructs the logs command.
func NewCmdLogs(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "logs [--follow] ID", "Show workload output"
	cmd.Long = "Write the stored standard output and standard error of a workload's first start " +
		"to standard output and standard error. With --follow, keep reading until both streams " +
		"are Complete, Empty, or Missing.\n\n" +
		"Exit status: 0 on success or help, 1 on failure or missing output, 2 on an interrupt."
	cmd.Example = "  afakt workload logs ID\n  afakt workload logs --follow ID"
	cmd.Args = cli.WrapArgs(cobra.ExactArgs(1))

	follow := cmd.Flags().Bool("follow", false, "Keep reading until both output streams end")

	cmd.RunE = func(command *cobra.Command, args []string) error {
		mode, err := opts.Process.ReadOutput(opts.Output, command.OutOrStdout())
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		request := Request{
			ID:           args[0],
			Follow:       *follow,
			PollInterval: defaultPollInterval,
			Out:          command.OutOrStdout(),
			ErrOut:       command.ErrOrStderr(),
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

type streamReader struct {
	kind    workloads.ReadWorkloadOutputParamsStream
	dst     io.Writer
	offset  int64
	done    bool
	missing bool
}

func (s *streamReader) drain(
	ctx context.Context, server Server, workloadID, startID string,
) (bool, error) {
	progressed := false

	for !s.done {
		advanced, err := s.readOnce(ctx, server, workloadID, startID)
		if err != nil {
			return progressed, err
		}

		if advanced {
			progressed = true
		}

		if !advanced {
			break
		}
	}

	return progressed, nil
}

func (s *streamReader) readOnce(
	ctx context.Context, server Server, workloadID, startID string,
) (bool, error) {
	readCtx, cancel := context.WithTimeout(ctx, readLimit)
	defer cancel()

	resp, err := server.ReadWorkloadOutputWithResponse(
		readCtx, workloadID, startID, s.kind, &workloads.ReadWorkloadOutputParams{
			Offset: strconv.FormatInt(s.offset, 10),
			Size:   strconv.Itoa(maxChunk),
		},
	)
	if err != nil {
		return false, cli.ServerError(err)
	}

	if resp.Headers200 == nil || !resp.Headers200.AfaktOutputState.Valid() ||
		resp.Headers200.AfaktOutputEnd < s.offset {
		return false, cli.AnswerError()
	}

	if len(resp.Body) > 0 {
		_, err = s.dst.Write(resp.Body)
		if err != nil {
			return false, fmt.Errorf("write %s: %w", s.kind, err)
		}
	}

	advanced := resp.Headers200.AfaktOutputEnd > s.offset || len(resp.Body) > 0
	s.offset = resp.Headers200.AfaktOutputEnd
	s.updateState(resp.Headers200.AfaktOutputState)

	return advanced, nil
}

func (s *streamReader) updateState(state workloads.WorkloadOutputState) {
	switch state {
	case workloads.WorkloadOutputStateComplete, workloads.WorkloadOutputStateEmpty:
		s.done = true
	case workloads.WorkloadOutputStateMissing:
		s.done = true
		s.missing = true
	case workloads.WorkloadOutputStateOpen:
	}
}

// Run reads stdout and stderr from the workload's first start.
func Run(ctx context.Context, server Server, request Request) error {
	workloadResp, err := server.GetWorkloadWithResponse(ctx, request.ID)
	if err != nil {
		return cli.ServerError(err)
	}

	found := workloadResp.JSON200
	if found == nil {
		return cli.AnswerError()
	}

	stdout := &streamReader{
		kind: workloads.ReadWorkloadOutputParamsStreamStdout, dst: request.Out,
		offset: 0, done: false, missing: false,
	}
	stderr := &streamReader{
		kind: workloads.ReadWorkloadOutputParamsStreamStderr, dst: request.ErrOut,
		offset: 0, done: false, missing: false,
	}

	err = followStreams(ctx, server, found, request, stdout, stderr)
	if err != nil {
		return err
	}

	if stdout.missing || stderr.missing {
		return cli.NewCodeError("output-missing", "Some output from the workload was lost.")
	}

	return nil
}

func followStreams(
	ctx context.Context, server Server, found *workloads.Workload, request Request,
	stdout, stderr *streamReader,
) error {
	pollInterval := request.PollInterval
	if pollInterval <= 0 {
		pollInterval = defaultPollInterval
	}

	for {
		progressed, err := pollStreams(ctx, server, found, stdout, stderr)
		if err != nil {
			return err
		}

		if !request.Follow || (stdout.done && stderr.done) {
			return nil
		}

		if progressed {
			continue
		}

		err = waitPoll(ctx, pollInterval)
		if err != nil {
			return err
		}
	}
}

func pollStreams(
	ctx context.Context, server Server, found *workloads.Workload, stdout, stderr *streamReader,
) (bool, error) {
	outProgressed, err := stdout.drain(ctx, server, found.Id, found.FirstStartID)
	if err != nil {
		return false, err
	}

	errProgressed, err := stderr.drain(ctx, server, found.Id, found.FirstStartID)
	if err != nil {
		return false, err
	}

	return outProgressed || errProgressed, nil
}

func waitPoll(ctx context.Context, interval time.Duration) error {
	timer := time.NewTimer(interval)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return errors.Join(context.Cause(ctx))
	case <-timer.C:
		return nil
	}
}
