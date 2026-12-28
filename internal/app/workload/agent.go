// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workload runs coding agents in workloads.
package workload

import (
	"cmp"
	"context"
	"errors"
	"io"
	"log/slog"

	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	maxStdout = 256 << 10 // Bytes.
	maxStderr = 16 << 10
)

// RunMain runs argv as the main process of a new workload, copies its output, and
// removes the workload. It writes serially to each stream and finishes writing
// before returning. The exit status is -1 if unknown. With a known status, an
// error means removal is unconfirmed. Without a status, [workload.ErrNotStarted]
// says the process certainly did not run.
type RunMain func(
	ctx context.Context, opts workload.LocalOptions, argv []string, stdout, stderr io.Writer,
) (string, int, error)

// Agent runs coding agents in workloads.
type Agent struct {
	Run RunMain
	// Log gets the error of a launch. Nil uses the default logger.
	//exhaustruct:optional
	Log *slog.Logger
}

// Launch runs the agent of a launch once. The caller has validated the launch, and
// its context controls the working time.
func (a Agent) Launch(ctx context.Context, launch workload.AgentLaunch) workload.AgentResult {
	result := workload.AgentResult{
		LaunchID: launch.LaunchID, Worker: launch.Worker, Outcome: "",
		Reason: "", WorkloadID: "", ExitCode: nil, Stdout: "", Stderr: "",
	}

	// Keep one extra byte from each stream to detect overflow.
	stdout := make(agentOutput, 0, maxStdout+1)
	stderr := make(agentOutput, 0, maxStderr+1)
	workloadID, code, err := a.Run(ctx,
		workload.LocalOptions{
			Image:      workload.PrivateImage + "@" + launch.ImageDigest,
			LLMProfile: launch.LLMProfile,
			Worker:     launch.Worker,
		},
		// End option parsing so words such as doctor are prompts.
		[]string{"claude", "-p", "--", launch.Prompt}, &stdout, &stderr)

	result.WorkloadID = workloadID
	result.Stdout = string(stdout[:min(len(stdout), maxStdout)])
	result.Stderr = string(stderr[:min(len(stderr), maxStderr)])

	if code >= 0 {
		result.ExitCode = &code
	}

	truncated := len(stdout) > maxStdout || len(stderr) > maxStderr
	result.Outcome, result.Reason = conclude(ctx, code, err, truncated)

	if err != nil && !canceled(ctx, err) {
		a.logError(ctx, result, err)
	}

	return result
}

// canceled reports whether err says only that somebody canceled the launch, and the
// workload is gone. That's no fault, so the log gets nothing.
func canceled(ctx context.Context, err error) bool {
	return errors.Is(ctx.Err(), context.Canceled) && errors.Is(err, context.Canceled) &&
		!errors.Is(err, workload.ErrNotStarted) && !errors.Is(err, workload.ErrNotRemoved)
}

// logError keeps the error of a launch. The result holds only a stable word, and
// the error can quote the guest, so it goes to the log and never to the agent.
func (a Agent) logError(ctx context.Context, result workload.AgentResult, err error) {
	log := cmp.Or(a.Log, slog.Default()).With("launch", result.LaunchID)

	if errors.Is(err, workload.ErrNotStarted) {
		log.WarnContext(ctx, "agent workload didn't start", "reason", err)

		return
	}

	// Beside a failed removal, only the word says that the output was too large.
	log.WarnContext(ctx, "agent launch ended with an error",
		"workload", result.WorkloadID, "reason", err, "afakt.result.reason", result.Reason)
}

// agentOutput fills a fixed-size buffer, then drains without calling another writer.
type agentOutput []byte

func (o *agentOutput) Write(data []byte) (int, error) {
	kept := min(len(data), cap(*o)-len(*o))
	*o = append(*o, data[:kept]...)

	return len(data), nil
}

func conclude(ctx context.Context, code int, err error, truncated bool) (agentrun.Outcome, string) {
	switch {
	case code < 0 && errors.Is(ctx.Err(), context.DeadlineExceeded):
		return agentrun.TimedOut, "time-limit"
	case code < 0 && errors.Is(err, workload.ErrNotStarted):
		return agentrun.Failed, "workload-not-started"
	case code < 0:
		return agentrun.Lost, "exit-unknown"
	case truncated:
		return agentrun.Failed, "output-too-large"
	case err != nil:
		return agentrun.Failed, "workload-not-removed"
	case code != 0:
		return agentrun.Failed, "harness-failed"
	default:
		return agentrun.Succeeded, ""
	}
}
