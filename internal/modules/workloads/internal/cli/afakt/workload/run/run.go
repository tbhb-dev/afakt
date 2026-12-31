// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package run creates a workload on the server, streams its output, and returns its exit status.
package run

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	// stopTimeout bounds the stop request sent after an interrupt or lost output stream.
	stopTimeout = 10 * time.Second
	// defaultPollInterval is the wait between polls while waiting for the instance to end.
	defaultPollInterval = 200 * time.Millisecond
	// killedStatus is the exit status of a process that a kill ended: 128 and the
	// number of SIGKILL.
	killedStatus = 128 + 9
)

// Server is what the command asks the server. The client of the API group workloads has it.
type Server interface {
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
	Spec         Spec
	Ops          Operations
	PollInterval time.Duration
	Out          io.Writer
	ErrOut       io.Writer
	Errors       io.Writer // Raw command stderr for afakt's own warnings.
}

// Runner creates a workload, streams its output, and returns its exit status.
type Runner func(context.Context, Server, Request) error

// NewCmdRun constructs the run command.
func NewCmdRun(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = "run --image REF [--vcpus N] [--memory SIZE] [--llm-profile PROVIDER:NAME] " +
		"[--github-token SECRET] [-- COMMAND [ARG...]]"
	cmd.Short = "Run a command in a new workload"
	cmd.Long = "Create a workload on the server, stream its standard output and standard error " +
		"as they arrive, and exit with the command's exit status. A command after -- is the " +
		"container's own main process, sent as typed with no wrapper. An interrupt, SIGTERM, " +
		"a closed terminal, a closed output pipe, or a lost output stream asks the server to " +
		"stop the workload. A closed pipe shows only at the next write to it. " +
		"A terminal shows control characters, control sequences and characters that turn the " +
		"direction of text as text, other than line breaks, tabs and colors. A file or a " +
		"pipe gets the bytes as they are.\n\n" +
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
	cmd.RunE = func(command *cobra.Command, args []string) error {
		return opts.execute(command, args, readSpec, run)
	}

	return cmd
}

func (opts Options) execute(
	command *cobra.Command, args []string,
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
		Ops:          opts.Ops,
		PollInterval: interval,
		Out:          out,
		ErrOut:       errOut,
		Errors:       command.ErrOrStderr(),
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
// and returns the command's exit status. Until a worker has claimed the instance, it
// says why one didn't take it.
func Run(ctx context.Context, server Server, request Request) error {
	created, err := request.Ops.Create(ctx, server, request.Spec)
	if err != nil {
		// Without an answer, there's no ID to stop the workload with.
		if ctx.Err() != nil && errors.Is(err, sdk.ErrUnknownResult) {
			return &unansweredCreateError{interrupt: interruptError(ctx)}
		}

		return tool(err)
	}

	if ctx.Err() != nil {
		stopWorkload(ctx, server, request.Ops, created.Id, created.FirstInstanceID, request.Errors)

		return tool(interruptError(ctx))
	}

	err = stream(ctx, server, request, created)
	if err != nil && !isOutputMissing(err) {
		return abandon(ctx, server, request, created, err)
	}

	followErr := err

	instance, err := waitFor(
		ctx, server, request, created, func(found *workloads.WorkloadInstance) bool {
			return found.State == workloads.WorkloadInstanceStateEnded
		},
	)
	if err != nil {
		return abandon(ctx, server, request, created, err)
	}

	return instanceResult(instance, created.Spec.Resources.Memory, followErr)
}

// abandon stops the first instance of created after err ended the wait for it.
func abandon(
	ctx context.Context, server Server, request Request, created *workloads.Workload, err error,
) error {
	stopWorkload(ctx, server, request.Ops, created.Id, created.FirstInstanceID, request.Errors)

	if ctx.Err() != nil {
		return tool(interruptError(ctx))
	}

	return tool(err)
}

// stream writes the output of the first instance of created once a worker has claimed
// it. Its error can say that some output is missing.
func stream(
	ctx context.Context, server Server, request Request, created *workloads.Workload,
) error {
	// No output exists before the claim, and a worker that can't take the instance
	// would otherwise leave this command silent.
	said := ""

	_, err := waitFor(ctx, server, request, created, func(found *workloads.WorkloadInstance) bool {
		line := refusalLine(found)
		if line != "" && line != said && request.Errors != nil {
			_, _ = fmt.Fprintf(request.Errors, "warning: %s\n", line)
			said = line
		}

		return found.State == workloads.WorkloadInstanceStateClaimed ||
			found.State == workloads.WorkloadInstanceStateEnded
	})
	if err != nil {
		return err
	}

	return request.Ops.Follow(
		ctx, server, created.Id, created.FirstInstanceID,
		request.PollInterval, request.Out, request.ErrOut,
	)
}

// refusalLine says why a worker didn't take an instance that waits for another try. It
// is empty for every other instance.
func refusalLine(instance *workloads.WorkloadInstance) string {
	refusal := instance.Refusal
	if instance.State != workloads.WorkloadInstanceStateWaiting || refusal == nil {
		return ""
	}

	line := fmt.Sprintf("worker %s didn't take the instance (%s)",
		visible(refusal.WorkerName), visible(refusal.Reason))
	if refusal.Message != nil && *refusal.Message != "" {
		line += ": " + visible(*refusal.Message)
	}

	return line + "; the server tries again"
}

// visible spells out each control and formatting character of text, so that a terminal
// shows it and doesn't act on it. A backslash of a Windows path stays one.
func visible(text string) string {
	var out strings.Builder

	for _, char := range text {
		if unicode.IsGraphic(char) {
			out.WriteRune(char)
		} else {
			quoted := strconv.QuoteRune(char)
			out.WriteString(quoted[1 : len(quoted)-1])
		}
	}

	return out.String()
}

// unansweredCreateError is an interrupt while the create request waited for its answer.
type unansweredCreateError struct{ interrupt error }

func (*unansweredCreateError) Error() string {
	return "the server may have created the workload; check afakt-next workload list"
}

func (e *unansweredCreateError) Unwrap() error { return e.interrupt }

// Hint is the command that shows whether the workload exists.
func (*unansweredCreateError) Hint() string { return "afakt-next workload list" }

// waitFor reads the first instance of created until done says that it's the one to return.
func waitFor(
	ctx context.Context, server Server, request Request, created *workloads.Workload,
	done func(*workloads.WorkloadInstance) bool,
) (*workloads.WorkloadInstance, error) {
	interval := request.PollInterval
	if interval <= 0 {
		interval = defaultPollInterval
	}

	for {
		instance, err := request.Ops.ReadInstance(ctx, server, created.Id, created.FirstInstanceID)
		if err != nil {
			return nil, err
		}

		if done(instance) {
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

// instanceResult is what the command returns for an ended instance of a workload with
// memory of this size.
func instanceResult(
	instance *workloads.WorkloadInstance, memory string, followErr error,
) error {
	if instance.ExitCode != nil && *instance.ExitCode != 0 {
		why := followErr
		if ranOut(instance) {
			why = memoryError(memory, followErr)
		}

		return errors.Join(cli.ChildExit(*instance.ExitCode, why))
	}

	if followErr != nil {
		return tool(followErr)
	}

	if instance.Outcome != nil && *instance.Outcome != workloads.WorkloadInstanceOutcomeSucceeded {
		message := "workload ended with outcome " + cli.Escape(string(*instance.Outcome))
		if instance.Reason != nil && *instance.Reason != "" {
			message += " (reason: " + cli.Escape(*instance.Reason) + ")"
		}

		message += workerWords(instance)

		return tool(cli.NewCodeError("workload-failed", message))
	}

	return nil
}

// ranOut says whether a kill that nobody asked afakt for ended the main process, which
// is what the system does in a workload without memory left.
func ranOut(instance *workloads.WorkloadInstance) bool {
	return *instance.ExitCode == killedStatus && instance.Outcome != nil &&
		*instance.Outcome == workloads.WorkloadInstanceOutcomeFailed
}

// memoryError says that the workload may have run out of memory. One error reaches the
// person, so it keeps what followErr says about missing output.
func memoryError(memory string, followErr error) error {
	words := "if nobody killed the command, the workload may have run out of memory: it has " +
		visible(memory)
	if followErr != nil {
		return cli.NewCodeError("output-missing", followErr.Error()+" Also, "+words+".")
	}

	return cli.NewCodeError("command-killed", words)
}

// workerWords is what the worker said about why the instance failed, such as where the
// log of a failed boot is. A refusal for another reason is of an earlier try.
func workerWords(instance *workloads.WorkloadInstance) string {
	refusal := instance.Refusal
	if refusal == nil || refusal.Message == nil || *refusal.Message == "" ||
		instance.Reason == nil || refusal.Reason != *instance.Reason {
		return ""
	}

	return fmt.Sprintf(" on the host of worker %s: %s",
		visible(refusal.WorkerName), visible(*refusal.Message))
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
