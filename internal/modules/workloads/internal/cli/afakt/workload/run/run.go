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

	module "go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	// stopTimeout bounds the stop request after a first signal or lost output.
	stopTimeout = 10 * time.Second
	// forceTimeout bounds the stop request of a second signal, which ends the run.
	forceTimeout = 2 * time.Second
	// sayLimit is how long a message may wait for a reader before the run goes on.
	sayLimit = 200 * time.Millisecond
	// terminationGrace is the time between a first signal and KILL.
	terminationGrace = "10s"
	// The server stops the instance after 30 seconds without a sign of its
	// client, so the client gives one far more often.
	attendInterval = 5 * time.Second
	attendTimeout  = 10 * time.Second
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
		ctx context.Context, params *workloads.CreateWorkloadParams,
		body workloads.CreateWorkloadJSONRequestBody, editors ...workloads.RequestEditorFn,
	) (*workloads.CreateWorkloadResponse, error)
	ReadWorkloadOutput(
		ctx context.Context, id workloads.WorkloadID, instance workloads.InstanceID,
		stream workloads.ReadWorkloadOutputParamsStream, params *workloads.ReadWorkloadOutputParams,
		editors ...workloads.RequestEditorFn,
	) (*http.Response, error)
	GetWorkloadInstanceWithResponse(
		ctx context.Context, id workloads.WorkloadID, instance workloads.InstanceID,
		params *workloads.GetWorkloadInstanceParams, editors ...workloads.RequestEditorFn,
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
	Screen       func(io.Writer) (io.Writer, func() error)
	Follow       func(context.Context, Server, string, string, time.Duration, io.Writer, io.Writer) error
	ReadInstance func(context.Context, Server, string, string) (*workloads.WorkloadInstance, error)
	StopInstance func(context.Context, Server, string, string, workloads.StopWorkloadInstanceJSONRequestBody) error
	PollInterval time.Duration
}

// Signals is what reaches a run from outside, from before its first request.
type Signals struct {
	// Interrupts gets each Ctrl-C and SIGTERM, also the second one.
	Interrupts <-chan module.Signal
	// Gone closes when the person's terminal is gone.
	Gone <-chan struct{}
	// TerminateMeansGone says that a SIGTERM is a closing console, as on Windows.
	TerminateMeansGone bool
}

// Options is what the command gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error) // The server's, once the flags are parsed.
	Process cli.Process
	Output  *cli.OutputFlags
	Ops     Operations
	// Subscribe starts to catch signals, until the caller calls what it returns.
	Subscribe func(context.Context) (Signals, func())
}

// Request is one workload run.
type Request struct {
	Spec Spec
	// Input is what the command gets as its standard input, or nil without -i.
	Input        io.Reader
	Ops          Operations
	PollInterval time.Duration
	// AttendInterval is the time between two signs of life. Zero uses 5 s.
	//exhaustruct:optional
	AttendInterval time.Duration
	Signals        Signals
	Out            io.Writer
	ErrOut         io.Writer
	Errors         io.Writer // Raw command stderr for afakt's own warnings.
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
		"container's own main process, sent as typed with no wrapper. Ctrl-C sends INT to the " +
		"command, and SIGTERM sends TERM. KILL follows 10 seconds later, and run prints the " +
		"rest of the output and returns the command's status. A second signal ends the command " +
		"at once. A closed output pipe asks the server to stop the workload at its next write. " +
		"If the terminal closes, the client dies, or it loses the server, the server stops the " +
		"workload once it has heard nothing from run for 30 seconds. " +
		"A terminal shows control characters, control sequences and characters that turn the " +
		"direction of text as text, other than line breaks, tabs and colors. A file or a " +
		"pipe gets the bytes as they are. With -i, standard input is read to its end, at " +
		"most 8 MiB, before the workload is created: the input is complete before the " +
		"command starts.\n\n" +
		"Exit status: the command's status when it runs, 2 on an interrupt, 125 for afakt's own failures."
	cmd.Example = "  afakt workload run --image example.test/agent@sha256:0123... -- echo hello\n" +
		"  afakt workload run --image example.test/agent@sha256:0123... " +
		"--llm-profile claude-code:primary --github-token work -- agent"
	// A usage error is afakt's own failure too, or it would read as the command's.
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

	// Before the first request, so that no signal is lost.
	caught, release := opts.Subscribe(context.WithoutCancel(command.Context()))
	defer release()

	request := Request{
		Spec:         spec,
		Input:        nil,
		Ops:          opts.Ops,
		PollInterval: interval,
		Signals:      caught,
		Out:          out,
		ErrOut:       errOut,
		Errors:       command.ErrOrStderr(),
	}

	if interactive {
		request.Input = command.InOrStdin()
	}

	err = opts.send(command.Context(), run, request)
	if cut, ok := errors.AsType[*cutError](err); ok {
		return endCut(cut, command.ErrOrStderr(), mode.OutputMode)
	}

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

// endCut says why the run ends at once. Nothing waits for a reader, so output
// that nobody reads doesn't hold up the end.
func endCut(cut *cutError, errOut io.Writer, mode cli.OutputMode) error {
	within(sayLimit, func() {
		cli.Exit(cut, errOut, mode)
	})

	return cli.ChildExit(statusInterrupted, nil)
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

// Run creates the workload, attends it while it streams its output, and returns
// the command's exit status. See [attendance] for what a signal does.
func Run(ctx context.Context, server Server, request Request) error {
	if ctx.Err() != nil {
		return tool(interruptError(ctx))
	}

	// From here on, signals arrive on their own channel, and none cancels a request.
	requests, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()

	spec, err := prepare(requests, server, request)
	if err != nil {
		return err
	}

	request.Spec = spec
	attending := &attendance{
		server: server, request: request,
		created: make(chan ids, 1), done: make(chan ending, 1),
		id: nil, signaled: nil,
	}

	go attending.work(requests)

	return attending.wait(requests)
}

// prepare stores the input, if there is one. The server has no workload yet, so a
// signal or a terminal that's gone until then ends the run at once.
func prepare(ctx context.Context, server Server, request Request) (Spec, error) {
	if request.Input == nil {
		return request.Spec, nil
	}

	storing, cancel := context.WithCancel(ctx)
	defer cancel()

	type result struct {
		spec Spec
		err  error
	}

	stored := make(chan result, 1)

	go func() {
		spec, err := withInput(storing, server, request)
		stored <- result{spec, err}
	}()

	select {
	case got := <-stored:
		return got.spec, tool(got.err)
	case <-request.Signals.Interrupts:
		return request.Spec, tool(new(cli.CancelError))
	case <-request.Signals.Gone:
		return request.Spec, &cutError{why: terminalGone, hint: ""}
	}
}

// maxInput is the most bytes that the server stores as one input.
const maxInput = 8 << 20

var errInputTooLarge = cli.NewCodeError("content-too-large",
	"standard input is over 8 MiB, the most that a command can get")

// withInput is the spec of the request, with a reference to its input once the
// server has all of it.
func withInput(ctx context.Context, server Server, request Request) (Spec, error) {
	spec := request.Spec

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

const (
	listCommand = "afakt-next workload list"
	unanswered  = "the server may have created the workload; check " + listCommand
)

// unansweredCreateError is an interrupt while the create request waited for its answer.
type unansweredCreateError struct{ interrupt error }

func (*unansweredCreateError) Error() string { return unanswered }

func (e *unansweredCreateError) Unwrap() error { return e.interrupt }

// Hint is the command that shows whether the workload exists.
func (*unansweredCreateError) Hint() string { return listCommand }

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

	// A command that handled the signal of a stop has its own status, also 0.
	if instance.Outcome != nil && *instance.Outcome != workloads.WorkloadInstanceOutcomeSucceeded &&
		(*instance.Outcome != workloads.WorkloadInstanceOutcomeStopped || instance.ExitCode == nil) {
		return tool(cli.NewCodeError("workload-failed", failure(instance)))
	}

	return nil
}

// failure says how an instance that didn't succeed ended.
func failure(instance *workloads.WorkloadInstance) string {
	message := "workload ended with outcome " + cli.Escape(string(*instance.Outcome))
	if instance.Reason != nil && *instance.Reason != "" {
		message += " (reason: " + cli.Escape(*instance.Reason) + ")"
	}

	// Why a worker refused the instance, in its own words.
	if instance.Refusal != nil && instance.Refusal.Message != nil {
		message += ": " + cli.Escape(*instance.Refusal.Message)
	}

	return message
}

// stopWorkload asks the server for a stop. It warns, and returns why, if the
// server takes none within limit.
func stopWorkload(
	ctx context.Context, server Server, ops Operations, made ids,
	body workloads.StopWorkloadInstanceJSONRequestBody, limit time.Duration, errorsOut io.Writer,
) error {
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), limit)
	defer cancel()

	err := ops.StopInstance(stopCtx, server, made.workload, made.first, body)
	if err != nil && errorsOut != nil {
		say(errorsOut, fmt.Sprintf("warning: could not stop workload %s: %s\n",
			cli.Escape(made.workload), cli.Escape(err.Error())))
	}

	return errors.Join(err)
}

// say writes text for a person, and gives up on a reader that doesn't read.
func say(out io.Writer, text string) {
	within(sayLimit, func() { _, _ = io.WriteString(out, text) })
}

// within runs write, and returns after limit at the latest.
func within(limit time.Duration, write func()) {
	written := make(chan struct{})

	go func() {
		defer close(written)

		write()
	}()

	select {
	case <-written:
	case <-time.After(limit):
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

// tool marks err as afakt's own failure, unless it's an interruption.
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
