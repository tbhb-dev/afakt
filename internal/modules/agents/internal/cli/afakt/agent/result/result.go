// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package result shows how one agent launch ended.
package result

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/shellword"
	"go.tbhb.dev/afakt/sdk/go/agents"
)

// The reasons of the API that change what a person has to know about a launch that
// didn't succeed. A reason with mayStillRun after it is about a workload that nobody has
// confirmed to be gone.
const (
	mayStillRun        = "WorkloadMayStillRun"
	notTaken           = "ActivityNotStarted"
	workloadNotStarted = "WorkloadNotStarted"
	workloadNotRemoved = "WorkloadNotRemoved"
	outputTooLarge     = "OutputTooLarge"
	outputMissing      = "OutputMissing"
	answerMissing      = "AnswerMissing"
)

// View is where and how a launch's result shows.
type View struct {
	Format      string // Of the output.
	Out, ErrOut io.Writer
	// Invocation is the start of a command line that reaches the same server.
	Invocation func() string
	// Screen makes a stream safe to show, and returns what writes its held end. Nil
	// screens a terminal and leaves a file or a pipe alone.
	Screen func(io.Writer) (io.Writer, func() error)
}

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
	failure := failureOf(view.Invocation, launch)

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

	screen := view.Screen
	if screen == nil {
		screen = terminalScreen
	}

	err := writeStream(screen, view.Out, launch.Stdout)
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
func failureOf(invocation func() string, launch agents.AgentLaunchResult) error {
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

	message := fmt.Sprintf("The agent launch %s ended as %s, with the reason %s and %s. %s",
		cli.Escape(launch.LaunchID), ended, cli.Escape(launch.Reason), status, aboutOutput(launch))

	workload, next := aboutWorkload(invocation, launch)

	return &hintedError{err: cli.NewCodeError(code, message+workload), hint: next}
}

// neverRan says whether no agent ran in the launch.
func neverRan(launch agents.AgentLaunchResult) bool {
	switch strings.TrimSuffix(launch.Reason, mayStillRun) {
	case notTaken, workloadNotStarted, "RepositoryRefused", "RefNotFound", "BranchNotFound",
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
	case launch.Outcome != agents.AgentLaunchResultOutcomeFailed || reason == workloadNotRemoved:
		return "Some of its output may be missing."
	default:
		return "The server reports no missing output."
	}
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
