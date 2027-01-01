// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package run creates a workload on the server, streams its output, and returns its exit status.
package run

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	// stopTimeout bounds the stop request sent after an interrupt or lost output stream.
	stopTimeout = 10 * time.Second
	// defaultPollInterval is the wait between polls while waiting for the instance to end.
	defaultPollInterval = 200 * time.Millisecond
)

// Server is what the command asks the server. The client of the API group workloads has it.
type Server interface {
	CreateWorkloadInputWithBodyWithResponse(
		ctx context.Context, params *workloads.CreateWorkloadInputParams, contentType string,
		body io.Reader, editors ...workloads.RequestEditorFn,
	) (*workloads.CreateWorkloadInputResponse, error)
	CreateWorkloadWithResponse(
		ctx context.Context, body workloads.CreateWorkloadJSONRequestBody,
		editors ...workloads.RequestEditorFn,
	) (*workloads.CreateWorkloadResponse, error)
	ReadWorkloadOutput(
		ctx context.Context, id workloads.WorkloadID, instance workloads.InstanceID,
		stream workloads.ReadWorkloadOutputParamsStream, params *workloads.ReadWorkloadOutputParams,
		editors ...workloads.RequestEditorFn,
	) (*http.Response, error)
	GetWorkloadInstanceWithResponse(
		ctx context.Context, id workloads.WorkloadID, instance workloads.InstanceID,
		editors ...workloads.RequestEditorFn,
	) (*workloads.GetWorkloadInstanceResponse, error)
	StopWorkloadInstanceWithResponse(
		ctx context.Context, id workloads.WorkloadID, instance workloads.InstanceID,
		body workloads.StopWorkloadInstanceJSONRequestBody, editors ...workloads.RequestEditorFn,
	) (*workloads.StopWorkloadInstanceResponse, error)
}

// Spec describes the workload to create.
type Spec struct {
	Image       string
	VCPUs       int
	Memory      string
	LLMProfile  string
	GitHubToken string // Name of a stored github-token secret, never a value.
	Command     []string
	// StdinContent is the stored input, which [Run] sets.
	StdinContent *workloads.WorkloadContentRef
}

// Operations holds the workload actions reused from create, logs, view, and stop.
// The parent workload package wires them to satisfy RFC 0018's M15 import rule.
type Operations struct {
	CheckArgs    func(*cobra.Command, []string) error
	BindFlags    func(*cobra.Command) func(*cobra.Command, []string) (Spec, error)
	Create       func(context.Context, Server, Spec) (*workloads.Workload, error)
	Warn         func(io.Writer, *workloads.Workload) error
	Screen       func(io.Writer) (io.Writer, func() error)
	Follow       func(context.Context, Server, string, string, time.Duration, io.Writer, io.Writer) error
	ReadInstance func(context.Context, Server, string, string) (*workloads.WorkloadInstance, error)
	StopInstance func(context.Context, Server, string, string) (*workloads.WorkloadInstance, error)
	PollInterval time.Duration
}

// Options is what the command gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error) // The server's, once the flags are parsed.
	Process cli.Process
	Output  *cli.OutputFlags
	Ops     Operations
}

// Request is one workload run.
type Request struct {
	Spec Spec
	// Input is what the command gets as its standard input, or nil without -i.
	Input        io.Reader
	Ops          Operations
	PollInterval time.Duration
	Out          io.Writer
	ErrOut       io.Writer
	Errors       io.Writer // Raw command stderr for af's own warnings.
}

// Runner creates a workload, streams its output, and returns its exit status.
type Runner func(context.Context, Server, Request) error

// NewCmdRun constructs the run command.
func NewCmdRun(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = "run --image REF [--vcpus N] [--memory SIZE] [--llm-profile PROVIDER:NAME] " +
		"[--github-token SECRET] [-i] [-- COMMAND [ARG...]]"
	cmd.Short = "Run a command in a new workload"
	cmd.Long = "Create a workload on the server, stream its standard output and standard error " +
		"as they arrive, and exit with the command's exit status. A command after -- is the " +
		"container's own main process, sent as typed with no wrapper. An interrupt, SIGTERM, " +
		"a closed terminal, a closed output pipe, or a lost output stream asks the server to " +
		"stop the workload. A closed pipe shows only at the next write to it. " +
		"A terminal shows control characters, control sequences and characters that turn the " +
		"direction of text as text, other than line breaks, tabs and colors. A file or a " +
		"pipe gets the bytes as they are. With -i, standard input is read to its end, at " +
		"most 8 MiB, before the workload is created: the input is complete before the " +
		"command starts.\n\n" +
		"Until a worker has taken the workload, standard error says why each one that was " +
		"to take it didn't.\n\n" +
		"Exit status: the command's status when it runs, 2 on an interrupt, 125 for af's own failures."
	cmd.Example = "  af workload run --image example.test/agent@sha256:0123... -- echo hello\n" +
		"  af workload run --image example.test/agent@sha256:0123... " +
		"--llm-profile claude-code:primary --github-token work -- agent"
	// A usage error is af's own failure too, or it would read as the command's.
	cmd.Args = func(command *cobra.Command, args []string) error {
		return tool(cli.WrapArgs(opts.Ops.CheckArgs)(command, args))
	}
	cmd.SetFlagErrorFunc(func(command *cobra.Command, err error) error {
		return tool(cli.FlagErrorFunc(command, err))
	})

	readSpec := opts.Ops.BindFlags(cmd)
	interactive := cmd.Flags().BoolP("interactive", "i", false,
		"Pass standard input to the command, complete before it starts")
	cmd.RunE = func(command *cobra.Command, args []string) error {
		return opts.execute(command, args, *interactive, readSpec, run)
	}

	return cmd
}

func (opts Options) execute(
	command *cobra.Command, args []string, interactive bool,
	readSpec func(*cobra.Command, []string) (Spec, error), run Runner,
) error {
	// A write to a closed pipe then fails, so that the run can stop its workload, and
	// doesn't end the program. That also holds for the error message, written afterward.
	signal.Ignore(syscall.SIGPIPE)

	spec, err := readSpec(command, args)
	if err != nil {
		return tool(cli.FlagErrorFunc(command, err))
	}

	mode, err := opts.Process.ReadOutput(opts.Output, command.OutOrStdout())
	if err != nil {
		return tool(cli.FlagErrorFunc(command, err))
	}

	out, endOut := opts.Ops.Screen(command.OutOrStdout())
	errOut, endErr := opts.Ops.Screen(command.ErrOrStderr())

	interval := opts.Ops.PollInterval
	if interval <= 0 {
		interval = defaultPollInterval
	}

	request := Request{
		Spec:         spec,
		Input:        nil,
		Ops:          opts.Ops,
		PollInterval: interval,
		Out:          out,
		ErrOut:       errOut,
		Errors:       command.ErrOrStderr(),
	}

	if interactive {
		request.Input = command.InOrStdin()
	}

	err = opts.send(command.Context(), run, request)

	// What a terminal writer held back shows also after a failure or interrupt.
	flushErr := errors.Join(endOut(), endErr())
	if err == nil && flushErr != nil {
		err = tool(flushErr)
	} else if flushErr != nil {
		err = errors.Join(err, flushErr)
	}

	if err != nil {
		return &cli.ModeError{Err: err, Mode: mode.OutputMode}
	}

	return nil
}

func (opts Options) send(ctx context.Context, run Runner, request Request) error {
	client, err := opts.Client()
	if err != nil {
		return tool(err)
	}

	server, err := workloads.NewClientWithResponses(client.URL(), workloads.WithHTTPClient(client))
	if err != nil {
		return tool(fmt.Errorf("make the client of workloads: %w", err))
	}

	return run(ctx, server, request)
}

// Run creates the workload, streams its output, stops it if interrupted or disconnected,
// and returns the command's exit status.
func Run(ctx context.Context, server Server, request Request) error {
	created, err := create(ctx, server, request)
	if err != nil {
		return err
	}

	// The run goes on, as it does when another of af's warnings can't be written.
	_ = request.Ops.Warn(request.Errors, created)

	if ctx.Err() != nil {
		stopWorkload(ctx, server, request.Ops, created.Id, created.FirstInstanceID, request.Errors)

		return tool(interruptError(ctx))
	}

	sayRefusals(ctx, server, request, created.Id, created.FirstInstanceID)

	followErr := request.Ops.Follow(
		ctx, server, created.Id, created.FirstInstanceID,
		request.PollInterval, request.Out, request.ErrOut,
	)
	if errors.Is(followErr, sdk.ErrCredentialsExpired) {
		return sdk.ErrStreamCredentialsExpired
	}

	if followErr != nil && !isOutputMissing(followErr) {
		stopWorkload(ctx, server, request.Ops, created.Id, created.FirstInstanceID, request.Errors)

		if ctx.Err() != nil {
			return tool(interruptError(ctx))
		}

		return tool(followErr)
	}

	instance, err := waitEnded(
		ctx, server, request.Ops, created.Id, created.FirstInstanceID, request.PollInterval,
	)
	if errors.Is(err, sdk.ErrCredentialsExpired) {
		return sdk.ErrStreamCredentialsExpired
	}

	if err != nil {
		stopWorkload(ctx, server, request.Ops, created.Id, created.FirstInstanceID, request.Errors)

		if ctx.Err() != nil {
			return tool(interruptError(ctx))
		}

		return tool(err)
	}

	return instanceResult(instance, followErr)
}

// sayRefusals says why each worker that was to take the instance didn't, until one has
// claimed it or it has ended. There's no output before that. It gives up at the first read
// that fails or at the end of ctx, because what follows meets the same and says so.
func sayRefusals(
	ctx context.Context, server Server, request Request, workloadID, instanceID string,
) {
	said := 0

	for {
		instance, err := request.Ops.ReadInstance(ctx, server, workloadID, instanceID)
		if err != nil || instance.State == workloads.WorkloadInstanceStateClaimed ||
			instance.State == workloads.WorkloadInstanceStateEnded {
			return
		}

		if refusal := instance.Refusal; refusal != nil && refusal.Count != said {
			said = refusal.Count
			_, _ = fmt.Fprintf(request.Errors,
				"warning: worker %s didn't take the workload: %s. The server tries again.\n",
				cli.Escape(refusal.WorkerName), refusalText(*refusal))
		}

		if waitPoll(ctx, request.PollInterval) != nil {
			return
		}
	}
}

// refusalText is a refusal's reason, with the worker's words if it has some.
func refusalText(refusal workloads.WorkloadInstanceRefusal) string {
	text := cli.Escape(refusal.Reason)
	if refusal.Message != nil && *refusal.Message != "" {
		text += ": " + cli.Escape(*refusal.Message)
	}

	return text
}

// create stores the input, if there is one, and then creates the workload.
func create(ctx context.Context, server Server, request Request) (*workloads.Workload, error) {
	spec, err := withInput(ctx, server, request)
	if err != nil {
		return nil, tool(err)
	}

	created, err := request.Ops.Create(ctx, server, spec)
	if err != nil {
		// Without an answer, there's no ID to stop the workload with.
		if ctx.Err() != nil && errors.Is(err, sdk.ErrUnknownResult) {
			return nil, &unansweredCreateError{interrupt: interruptError(ctx)}
		}

		return nil, tool(err)
	}

	return created, nil
}

// maxInput is the most bytes that the server stores as one input.
const maxInput = 8 << 20

var errInputTooLarge = cli.NewCodeError("content-too-large",
	"standard input is over 8 MiB, the most that a command can get")

// withInput is the spec of the request, with a reference to its input once the
// server has all of it.
func withInput(ctx context.Context, server Server, request Request) (Spec, error) {
	spec := request.Spec
	if request.Input == nil {
		return spec, nil
	}

	var err error

	spec.StdinContent, err = storeInput(ctx, server, request.Input)

	return spec, err
}

// storeInput reads source to its end, and stores it on the server.
func storeInput(
	ctx context.Context, server Server, source io.Reader,
) (*workloads.WorkloadContentRef, error) {
	data, err := readInput(ctx, source)
	if err != nil {
		return nil, err
	}

	sum := sha256.Sum256(data)
	params := &workloads.CreateWorkloadInputParams{
		Size: strconv.Itoa(len(data)), Digest: "sha256:" + hex.EncodeToString(sum[:]),
	}

	response, err := server.CreateWorkloadInputWithBodyWithResponse(
		ctx, params, "application/octet-stream", bytes.NewReader(data),
	)
	if err != nil {
		return nil, serverfailure.ServerError(err)
	}

	if response.JSON201 == nil {
		return nil, serverfailure.AnswerError()
	}

	return response.JSON201, nil
}

// readInput reads all of source, unless ctx ends first. A read of a terminal or a
// pipe can't be canceled, so it goes on until the program ends.
func readInput(ctx context.Context, source io.Reader) ([]byte, error) {
	type result struct {
		data []byte
		err  error
	}

	read := make(chan result, 1)

	go func() {
		data, err := io.ReadAll(io.LimitReader(source, maxInput+1))
		read <- result{data, err}
	}()

	select {
	case <-ctx.Done():
		return nil, interruptError(ctx)
	case got := <-read:
		switch {
		case got.err != nil:
			return nil, fmt.Errorf("read standard input: %w", got.err)
		case len(got.data) > maxInput:
			return nil, errInputTooLarge
		}

		return got.data, nil
	}
}

// unansweredCreateError is an interrupt while the create request waited for its answer.
type unansweredCreateError struct{ interrupt error }

func (*unansweredCreateError) Error() string {
	return "the server may have created the workload; check af-next workload list"
}

func (e *unansweredCreateError) Unwrap() error { return e.interrupt }

// Hint is the command that shows whether the workload exists.
func (*unansweredCreateError) Hint() string { return "af-next workload list" }

func waitEnded(
	ctx context.Context, server Server, ops Operations,
	workloadID, instanceID string, interval time.Duration,
) (*workloads.WorkloadInstance, error) {
	if interval <= 0 {
		interval = defaultPollInterval
	}

	for {
		instance, err := ops.ReadInstance(ctx, server, workloadID, instanceID)
		if err != nil {
			return nil, err
		}

		if instance.State == workloads.WorkloadInstanceStateEnded {
			return instance, nil
		}

		err = waitPoll(ctx, interval)
		if err != nil {
			return nil, err
		}
	}
}

func waitPoll(ctx context.Context, interval time.Duration) error {
	timer := time.NewTimer(interval)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return interruptError(ctx)
	case <-timer.C:
		return nil
	}
}

func instanceResult(instance *workloads.WorkloadInstance, followErr error) error {
	if instance.ExitCode != nil && *instance.ExitCode != 0 {
		return errors.Join(cli.ChildExit(*instance.ExitCode, followErr))
	}

	if followErr != nil {
		return tool(followErr)
	}

	if instance.Outcome != nil && *instance.Outcome != workloads.WorkloadInstanceOutcomeSucceeded {
		message := "workload ended with outcome " + cli.Escape(string(*instance.Outcome))
		if instance.Reason != nil && *instance.Reason != "" {
			message += " (reason: " + cli.Escape(*instance.Reason) + ")"
		}

		if instance.Refusal != nil {
			message += ": " + refusalText(*instance.Refusal)
		}

		return tool(cli.NewCodeError("workload-failed", message))
	}

	return nil
}

func stopWorkload(
	ctx context.Context, server Server, ops Operations,
	workloadID, instanceID string, errorsOut io.Writer,
) {
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
	defer cancel()

	_, err := ops.StopInstance(stopCtx, server, workloadID, instanceID)
	if err != nil && errorsOut != nil {
		_, _ = fmt.Fprintf(errorsOut, "warning: could not stop workload %s: %s\n",
			cli.Escape(workloadID), cli.Escape(err.Error()))
	}
}

func isOutputMissing(err error) bool {
	code, ok := cli.ErrorCode(err)

	return ok && code == "output-missing"
}

func interruptError(ctx context.Context) error {
	cause := context.Cause(ctx)
	if cause == nil {
		return context.Canceled
	}

	return errors.Join(cause)
}

// tool marks err as af's own failure, unless it's an interruption.
func tool(err error) error {
	if err == nil || isInterrupted(err) {
		return errors.Join(err)
	}

	return &cli.ToolError{Err: err}
}

func isInterrupted(err error) bool {
	_, canceled := errors.AsType[*cli.CancelError](err)

	return canceled || errors.Is(err, context.Canceled)
}
