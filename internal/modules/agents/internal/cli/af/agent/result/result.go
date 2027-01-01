// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package result reads one agent launch from the server and shows how it ended.
package result

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/attribution"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	"go.tbhb.dev/afakt/internal/platform/cli/shellword"
	"go.tbhb.dev/afakt/internal/platform/typeid"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/agents"
)

const idPrefix = "agent_launch"

// The reasons of the API that change what a person has to know about a launch that
// didn't succeed. A reason with mayStillRun after it is about a workload that nobody has
// confirmed to be gone.
const (
	mayStillRun            = "WorkloadMayStillRun"
	notTaken               = "ActivityNotStarted"
	workloadNotStarted     = "WorkloadNotStarted"
	workloadNotRemoved     = "WorkloadNotRemoved"
	outputTooLarge         = "OutputTooLarge"
	outputMissing          = "OutputMissing"
	answerMissing          = "AnswerMissing"
	imageTokenMissing      = "ImageTokenMissing"
	imageTokenRefused      = "ImageTokenRefused"
	imageNotFound          = "ImageNotFound"
	imageProcessorMismatch = "ImageProcessorMismatch"
)

var errLaunchID = errors.New("LAUNCH takes the ID of a launch, which agent run prints: " +
	"agent_launch_ and 26 characters")

// Server is what the command asks the server. The client of the API group agents has it.
type Server interface {
	GetAgentLaunchResultWithResponse(
		ctx context.Context, id string, editors ...agents.RequestEditorFn,
	) (*agents.GetAgentLaunchResultResponse, error)
}

// Options is what the command gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error) // The server's, once the flags are parsed.
	Process cli.Process
	Output  *cli.OutputFlags
	// Invocation is the start of a command line that reaches the same server.
	Invocation func() string
	// SecretInvocation is the start of a command line that reaches the same server with
	// the program that has the secret commands.
	SecretInvocation func() string
}

// View is where and how a launch's result shows.
type View struct {
	Format      string // Of the output.
	Out, ErrOut io.Writer
	// Invocation is the start of a command line that reaches the same server.
	Invocation func() string
	// SecretInvocation is the start of a command line that reaches the same server with
	// the program that has the secret commands.
	SecretInvocation func() string
	// Screen makes a stream safe to show, and returns what writes its held end. Nil
	// screens a terminal and leaves a file or a pipe alone.
	Screen func(io.Writer) (io.Writer, func() error)
}

// Request is one read of a launch.
type Request struct {
	LaunchID string
	View     View
}

// Runner reads a launch and shows it.
type Runner func(context.Context, Server, Request) error

// NewCmdResult constructs the result command.
func NewCmdResult(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "result LAUNCH", "Show how an agent launch ended"
	cmd.Long = "Read one agent launch from the server. After it has ended, print the agent's " +
		"standard output on standard output and its standard error on standard error. " +
		"A terminal shows control characters, control sequences and " +
		"characters that turn the direction of text as text, other than line breaks, tabs " +
		"and colors. A file or a pipe gets the bytes as they are. With --json, print one " +
		"object with the whole result.\n\n" +
		"Exit status: 0 if the agent succeeded or on help, 1 if it didn't succeed, hasn't " +
		"finished, or the server can't say, 2 on an interrupt."
	cmd.Example = "  af agent result LAUNCH"
	cmd.Args = cli.WrapArgs(cobra.ExactArgs(1))
	cmd.RunE = func(command *cobra.Command, args []string) error {
		// The argument isn't repeated, because someone can have pasted a secret.
		parsed, err := typeid.Parse(idPrefix, args[0])
		if err != nil || parsed != args[0] {
			return cli.FlagErrorFunc(command, errLaunchID)
		}

		mode, err := opts.Process.ReadOutput(opts.Output, command.OutOrStdout())
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		err = opts.send(command.Context(), run, Request{
			LaunchID: args[0],
			View: View{
				Format: mode.Format, Out: command.OutOrStdout(), ErrOut: command.ErrOrStderr(),
				Invocation: opts.Invocation, SecretInvocation: opts.SecretInvocation,
				Screen: nil,
			},
		})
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

	server, err := agents.NewClientWithResponses(client.URL(), agents.WithHTTPClient(client))
	if err != nil {
		return fmt.Errorf("make the client of agents: %w", err)
	}

	return run(ctx, server, request)
}

// Run shows the result of a launch that has ended, and fails for one that still runs.
func Run(ctx context.Context, server Server, request Request) error {
	launch, ended, err := Read(ctx, server, request.LaunchID)

	switch {
	case ctx.Err() != nil:
		return errors.Join(new(cli.CancelError))
	case err != nil:
		return err
	case !ended:
		if request.View.Format != cli.ModeJSON {
			err = attribution.Print(request.View.ErrOut, launch.Requester, launch.RequesterClaims)
			if err != nil {
				return fmt.Errorf("write the requester of the launch %s: %w", request.LaunchID, err)
			}
		}

		next := request.View.Invocation() + " agent result " + request.LaunchID

		return &hintedError{
			err: cli.NewCodeError("launch-running", "The agent of the launch "+
				request.LaunchID+" hasn't finished. Read its result later: "+next),
			hint: next,
		}
	default:
		return Show(request.View, launch)
	}
}

// Read asks the server once about a launch. ended is false while the launch runs. An
// error that another try can get past has a method Retryable.
func Read(
	ctx context.Context, server Server, launchID string,
) (agents.AgentLaunchResult, bool, error) {
	var none agents.AgentLaunchResult

	response, err := server.GetAgentLaunchResultWithResponse(ctx, launchID)

	switch {
	case err != nil:
		return none, false, readFailure(launchID, err)
	case response.JSON200 != nil && response.JSON200.LaunchID == launchID:
		return *response.JSON200, true, nil
	case response.JSON202 != nil && response.JSON202.LaunchID == launchID:
		none.Requester = response.JSON202.Requester
		none.RequesterClaims = response.JSON202.RequesterClaims

		return none, false, nil
	default:
		return none, false, serverfailure.AnswerError()
	}
}

func readFailure(launchID string, err error) error {
	refused, answered := errors.AsType[*sdk.Error](err)

	switch {
	case answered && refused.Problem.Code == "LaunchNotFound":
		return cli.NewCodeError("launch-not-found", "The server has no record of the launch "+
			launchID+". A restart of a server that lost its data, or another server, can be "+
			"the cause. No new agent was started.")
	case answered && refused.Status < http.StatusInternalServerError,
		errors.Is(err, sdk.ErrAnswerTooLarge), serverfailure.Unreadable(err):
		return serverfailure.ServerError(err)
	default:
		return &retryableError{err: serverfailure.ServerError(err)}
	}
}

// retryableError is a failed read that another try can get past.
type retryableError struct{ err error }

func (e *retryableError) Error() string { return e.err.Error() }
func (e *retryableError) Unwrap() error { return e.err }

// Retryable marks the failure.
func (*retryableError) Retryable() bool { return true }

// hintedError is a failure with the command that goes on from it.
type hintedError struct {
	err  error
	hint string
}

func (e *hintedError) Error() string { return e.err.Error() }
func (e *hintedError) Unwrap() error { return e.err }

// Hint is the command that goes on from here.
func (e *hintedError) Hint() string { return e.hint }

// Show prints a launch that has ended: the agent's two streams, or with --json one
// object. It returns an error for every outcome but a success.
func Show(view View, launch agents.AgentLaunchResult) error {
	failure := failureOf(view, launch)
	// For JSON, which has the server's message as it is.
	if launch.Message != nil {
		launch.Message = new(reaching(view.SecretInvocation, *launch.Message))
	}

	err := write(view, launch, failure != nil)
	if err != nil {
		return fmt.Errorf("write the result of the launch %s: %w", cli.Escape(launch.LaunchID), err)
	}

	return failure
}

// write prints the result. failed says that an error follows on standard error.
func write(view View, launch agents.AgentLaunchResult, failed bool) error {
	if view.Format == cli.ModeJSON {
		return errors.Join(cli.WriteJSON(view.Out,
			map[string]any{"schema_version": "v1", "launch": launch}))
	}

	err := attribution.Print(view.ErrOut, launch.Requester, launch.RequesterClaims)
	if err != nil {
		return err
	}

	screen := view.Screen
	if screen == nil {
		screen = terminalScreen
	}

	err = writeStream(screen, view.Out, launch.Stdout)
	if err != nil {
		return err
	}

	err = writeStream(screen, view.ErrOut, launch.Stderr)
	// The error line starts a line of its own.
	if err == nil && failed && launch.Stderr != "" && !strings.HasSuffix(launch.Stderr, "\n") {
		_, err = io.WriteString(view.ErrOut, "\n")
	}

	return errors.Join(err)
}

func writeStream(
	screen func(io.Writer) (io.Writer, func() error), stream io.Writer, text string,
) error {
	out, flush := screen(stream)

	_, err := io.WriteString(out, text)

	return errors.Join(err, flush())
}

// terminalScreen shows as text what a terminal would obey. A file or a pipe gets the
// bytes as they are.
func terminalScreen(out io.Writer) (io.Writer, func() error) {
	if !cli.IsTerminal(out) {
		return out, func() error { return nil }
	}

	text := cli.NewTerminalText(out)

	return text, text.Flush
}

// failureOf says why a launch didn't succeed, whether output is missing, and whether its
// workload may still run. It's nil after a success.
func failureOf(view View, launch agents.AgentLaunchResult) error {
	var code, ended string

	switch launch.Outcome {
	case agents.AgentLaunchResultOutcomeSucceeded:
		return nil
	case agents.AgentLaunchResultOutcomeTimedOut:
		code, ended = "launch-timed-out", "timed-out"
	case agents.AgentLaunchResultOutcomeLost:
		code, ended = "launch-lost", "lost"
	case agents.AgentLaunchResultOutcomeFailed:
		code, ended = "launch-failed", "failed"
	default:
		code, ended = "launch-failed", cli.Escape(string(launch.Outcome))
	}

	status := "no exit status"
	if launch.ExitCode != nil {
		status = "exit status " + strconv.Itoa(*launch.ExitCode)
	}

	message := fmt.Sprintf("The agent launch %s ended as %s, with the reason %s and %s.%s %s",
		cli.Escape(launch.LaunchID), ended, cli.Escape(launch.Reason), status,
		detailSentence(view.SecretInvocation, launch.Message), aboutOutput(launch))

	workload, next := aboutWorkload(view.Invocation, launch)
	if next == "" && (launch.Reason == imageTokenMissing || launch.Reason == imageTokenRefused) {
		next = view.SecretInvocation() + " secret create github-packages-token NAME"
	}

	return &hintedError{err: cli.NewCodeError(code, message+workload), hint: next}
}

func detailSentence(invocation func() string, detail *string) string {
	if detail == nil || *detail == "" {
		return ""
	}

	// Escape first, so that the command line stays as a shell reads it.
	return " " + strings.TrimSuffix(reaching(invocation, cli.Escape(*detail)), ".") + "."
}

// reaching puts this command line where the server's text names the program, because the
// server doesn't know the socket that reaches it.
func reaching(invocation func() string, text string) string {
	return strings.ReplaceAll(text, "afakt-next secret ", invocation()+" secret ")
}

// neverRan says whether no agent ran in the launch.
func neverRan(launch agents.AgentLaunchResult) bool {
	switch strings.TrimSuffix(launch.Reason, mayStillRun) {
	case notTaken, workloadNotStarted, imageTokenMissing, imageTokenRefused, imageNotFound,
		imageProcessorMismatch, "RepositoryRefused", "RefNotFound", "BranchNotFound",
		"CommitNotFound", "WorkspaceFull":
		return launch.Outcome != agents.AgentLaunchResultOutcomeLost
	default:
		return false
	}
}

// aboutOutput says whether some of the agent's output is missing, as far as the result
// tells.
func aboutOutput(launch agents.AgentLaunchResult) string {
	reason := strings.TrimSuffix(launch.Reason, mayStillRun)

	switch {
	case neverRan(launch) && reason == notTaken:
		return "No worker took it in time, so the agent didn't run and there's no output."
	case neverRan(launch):
		return "The agent didn't run, so there's no output."
	case reason == outputTooLarge:
		return "The agent wrote more than the limit, so the rest of its output is missing."
	case reason == outputMissing:
		return "Some of its output didn't reach the server, so it's missing."
	case reason == answerMissing:
		return "The agent ended without an answer."
	case unfinished(launch):
		return "Some of its output may be missing."
	default:
		return "The server reports no missing output."
	}
}

// unfinished says whether the launch ended in a way that doesn't tell that all of its
// output arrived, such as before anybody confirmed that its workload is gone.
func unfinished(launch agents.AgentLaunchResult) bool {
	return launch.Outcome != agents.AgentLaunchResultOutcomeFailed ||
		launch.Reason == workloadNotRemoved || strings.HasSuffix(launch.Reason, mayStillRun)
}

// aboutWorkload says whether the workload may still run, and returns the command that
// shows it.
func aboutWorkload(invocation func() string, launch agents.AgentLaunchResult) (string, string) {
	mayRun := launch.Outcome == agents.AgentLaunchResultOutcomeLost ||
		strings.HasSuffix(launch.Reason, mayStillRun) || launch.Reason == workloadNotRemoved
	// A launch that fails for its output can end before its workload is gone.
	unsaid := launch.Reason == outputTooLarge

	var said string

	switch {
	case mayRun:
		said = "may still run"
	case unsaid:
		said = "may not be gone yet"
	case neverRan(launch):
		return "", ""
	default:
		return " Its workload doesn't run anymore.", ""
	}

	name := "Its workload"
	if launch.WorkloadID != "" {
		name += " " + cli.Escape(launch.WorkloadID)
	}

	if launch.Worker != "" {
		name += " on the worker " + cli.Escape(launch.Worker)
	}

	if launch.WorkloadID == "" {
		return " " + name + " " + said + ".", ""
	}

	next := invocation() + " workload view " + shellword.Quote(launch.WorkloadID)

	return " " + name + " " + said + ": " + next, next
}
