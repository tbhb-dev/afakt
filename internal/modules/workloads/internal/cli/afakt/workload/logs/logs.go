// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package logs writes the output streams of a workload's first instance.
package logs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	// maxChunk is the largest read the output endpoint permits.
	maxChunk = 1 << 20
	// DefaultPollInterval is the wait between polls while following Open streams.
	DefaultPollInterval = 200 * time.Millisecond
	// readLimit covers the server's 25-second store read and 30-second write deadline.
	readLimit = 35 * time.Second
	// maxDrops is how many answers in a row can break off without a byte.
	maxDrops = 5
)

// OutputReader reads one output stream of a workload instance.
type OutputReader interface {
	// ReadWorkloadOutput leaves the body unread, so that an answer that breaks off still
	// gives the bytes that arrived.
	ReadWorkloadOutput(
		ctx context.Context, id workloads.WorkloadID, instance workloads.InstanceID,
		stream workloads.ReadWorkloadOutputParamsStream, params *workloads.ReadWorkloadOutputParams,
		editors ...workloads.RequestEditorFn,
	) (*http.Response, error)
}

// Server is what the command asks the server.
type Server interface {
	GetWorkloadWithResponse(
		ctx context.Context, id workloads.WorkloadID, editors ...workloads.RequestEditorFn,
	) (*workloads.GetWorkloadResponse, error)
	OutputReader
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
	// Patience is how long a read that gets no answer is sent again. Zero gives up
	// at the first.
	//exhaustruct:optional
	Patience    time.Duration
	Out, ErrOut io.Writer
}

// Runner reads stdout and stderr of the workload's first instance.
type Runner func(context.Context, Server, Request) error

// NewCmdLogs constructs the logs command.
func NewCmdLogs(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "logs [--follow] ID", "Show workload output"
	cmd.Long = "Write the stored standard output and standard error of a workload's first instance " +
		"to standard output and standard error. With --follow, keep reading until both streams " +
		"are Complete, Empty, or Missing. A terminal shows control characters, control " +
		"sequences and characters that turn the direction of text as text, other than line " +
		"breaks, tabs and colors. A file or a pipe gets the bytes as they are.\n\n" +
		"Exit status: 0 on success or help, 1 on failure or missing output, 2 on an interrupt."
	cmd.Example = "  afakt workload logs ID\n  afakt workload logs --follow ID"
	cmd.Args = cli.WrapArgs(cobra.ExactArgs(1))

	follow := cmd.Flags().Bool("follow", false, "Keep reading until both output streams end")

	cmd.RunE = func(command *cobra.Command, args []string) error {
		mode, err := opts.Process.ReadOutput(opts.Output, command.OutOrStdout())
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		out, endOut := Screen(command.OutOrStdout())
		errOut, endErr := Screen(command.ErrOrStderr())

		request := Request{
			ID:           args[0],
			Follow:       *follow,
			PollInterval: DefaultPollInterval,
			Out:          out,
			ErrOut:       errOut,
		}

		err = opts.send(command.Context(), run, request)
		// What a terminal writer held back shows also after a failure.
		err = errors.Join(err, endOut(), endErr())
		if err != nil {
			return &cli.ModeError{Err: err, Mode: mode.OutputMode}
		}

		return nil
	}

	return cmd
}

// Screen returns where a stream of the workload goes, and what shows its end. Each stream
// is judged alone, because one can go to a file while the other stays on the terminal.
func Screen(out io.Writer) (io.Writer, func() error) {
	if !cli.IsTerminal(out) {
		return out, func() error { return nil }
	}

	text := cli.NewTerminalText(out)

	return text, text.Flush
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
	kind     workloads.ReadWorkloadOutputParamsStream
	dst      io.Writer
	patience time.Duration
	offset   int64 // Of the first byte that dst doesn't have yet.
	drops    int   // Answers in a row that broke off without a byte.
	done     bool
	missing  bool
}

// drain reads until an answer has nothing more. The state is that of the whole stream, so
// it doesn't say that the bytes read so far are all of them.
func (s *streamReader) drain(
	ctx context.Context, server OutputReader, workloadID, instanceID string, pause time.Duration,
) (bool, error) {
	progressed := false

	for !s.done {
		advanced, err := s.readOnce(ctx, server, workloadID, instanceID, pause)
		if err != nil {
			return progressed, err
		}

		if !advanced {
			break
		}

		progressed = true
	}

	return progressed, nil
}

// readOnce reads one range, and reports whether there can be more to read right away.
func (s *streamReader) readOnce(
	ctx context.Context, server OutputReader, workloadID, instanceID string, pause time.Duration,
) (bool, error) {
	resp, cancel, err := s.ask(ctx, server, workloadID, instanceID)
	if err != nil {
		return false, serverfailure.ServerError(err)
	}

	defer cancel()
	defer func() { _ = resp.Body.Close() }()

	state, end, err := s.answerHead(resp)
	if err != nil {
		return false, err
	}

	want := end - s.offset

	// What arrived before a failure is written, and the next read goes on after it.
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, want+1))
	if int64(len(body)) > want {
		return false, serverfailure.AnswerError()
	}

	if len(body) > 0 {
		_, err = s.dst.Write(body)
		if err != nil {
			return false, fmt.Errorf("write %s: %w", s.kind, err)
		}

		s.offset += int64(len(body))
		s.drops = 0
	}

	if readErr != nil || s.offset < end {
		return s.dropped(ctx, len(body), pause)
	}

	s.drops = 0
	s.updateState(state, want == 0)

	return want > 0, nil
}

// ask sends the read of the next range, again while the server gives no answer. The
// offset stays, so no byte gets lost or shows twice. The caller calls the function
// that ask returns once it has read the body.
func (s *streamReader) ask(
	ctx context.Context, server OutputReader, workloadID, instanceID string,
) (*http.Response, context.CancelFunc, error) {
	silence := serverfailure.Silence{Limit: s.patience}

	for {
		began := time.Now()
		readCtx, cancel := context.WithTimeout(ctx, readLimit)

		resp, err := server.ReadWorkloadOutput(
			readCtx, workloadID, instanceID, s.kind, &workloads.ReadWorkloadOutputParams{
				Offset: strconv.FormatInt(s.offset, 10),
				Size:   strconv.Itoa(maxChunk),
			},
		)
		if err == nil {
			return resp, cancel, nil
		}

		cancel()

		if !silence.Again(ctx, began, err) {
			return nil, nil, errors.Join(err)
		}
	}
}

// answerHead returns the stream's state and the offset after an answer's last byte.
func (s *streamReader) answerHead(
	resp *http.Response,
) (workloads.WorkloadOutputState, int64, error) {
	state := workloads.WorkloadOutputState(resp.Header.Get("Afakt-Output-State"))

	end, err := strconv.ParseInt(resp.Header.Get("Afakt-Output-End"), 10, 64)
	if err != nil || resp.StatusCode != http.StatusOK || !state.Valid() ||
		end < s.offset || end-s.offset > maxChunk {
		return "", 0, serverfailure.AnswerError()
	}

	return state, end, nil
}

// dropped waits before the next read, after an answer that broke off.
func (s *streamReader) dropped(ctx context.Context, got int, pause time.Duration) (bool, error) {
	if got == 0 {
		s.drops++
	}

	if s.drops >= maxDrops {
		return false, cli.NewCodeError("output-interrupted", "The connection to the server "+
			"keeps breaking off in the middle of the output. Run the command again.")
	}

	err := waitPoll(ctx, pause)

	return err == nil, err
}

// updateState takes the state of the stream from an answer, which was empty at the end of
// what's stored.
func (s *streamReader) updateState(state workloads.WorkloadOutputState, atEnd bool) {
	if state == workloads.WorkloadOutputStateMissing {
		s.missing = true
	}

	s.done = atEnd && state != workloads.WorkloadOutputStateOpen
}

// Run reads stdout and stderr from the workload's first instance.
func Run(ctx context.Context, server Server, request Request) error {
	workloadResp, err := server.GetWorkloadWithResponse(ctx, request.ID)
	if err != nil {
		return serverfailure.ServerError(err)
	}

	found := workloadResp.JSON200
	if found == nil {
		return serverfailure.AnswerError()
	}

	return Follow(ctx, server, found.Id, found.FirstInstanceID, request)
}

// Follow reads stdout and stderr from the given workload instance.
func Follow(
	ctx context.Context, server OutputReader, workloadID, instanceID string, request Request,
) error {
	stdout := &streamReader{
		kind: workloads.ReadWorkloadOutputParamsStreamStdout, dst: request.Out,
		patience: request.Patience, offset: 0, drops: 0, done: false, missing: false,
	}
	stderr := &streamReader{
		kind: workloads.ReadWorkloadOutputParamsStreamStderr, dst: request.ErrOut,
		patience: request.Patience, offset: 0, drops: 0, done: false, missing: false,
	}

	err := followStreams(ctx, server, workloadID, instanceID, request, stdout, stderr)
	if err != nil {
		return err
	}

	if stdout.missing || stderr.missing {
		return cli.NewCodeError("output-missing", "Some output from the workload was lost.")
	}

	return nil
}

func followStreams(
	ctx context.Context, server OutputReader, workloadID, instanceID string, request Request,
	stdout, stderr *streamReader,
) error {
	pollInterval := request.PollInterval
	if pollInterval <= 0 {
		pollInterval = DefaultPollInterval
	}

	for {
		progressed, err := pollStreams(ctx, server, workloadID, instanceID, pollInterval,
			stdout, stderr)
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
	ctx context.Context, server OutputReader, workloadID, instanceID string, pause time.Duration,
	stdout, stderr *streamReader,
) (bool, error) {
	outProgressed, err := stdout.drain(ctx, server, workloadID, instanceID, pause)
	if err != nil {
		return false, err
	}

	errProgressed, err := stderr.drain(ctx, server, workloadID, instanceID, pause)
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
