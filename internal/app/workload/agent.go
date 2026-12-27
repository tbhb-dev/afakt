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
	// Log gets the reason of a failed start. Nil uses the default logger.
	//exhaustruct:optional
	Log *slog.Logger
}

// Launch validates the request and runs its agent once. The caller's context
// controls the working time.
func (a Agent) Launch(ctx context.Context, launch workload.AgentLaunch) workload.AgentResult {
	result := workload.AgentResult{
		LaunchID: launch.LaunchID, Worker: launch.Worker, Outcome: agentrun.Failed,
		Reason: "invalid-launch", WorkloadID: "", ExitCode: nil, Stdout: "", Stderr: "",
	}
	if launch.Validate() != nil {
		return result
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

	// The result holds only a stable word, so this log has why the start failed.
	if errors.Is(err, workload.ErrNotStarted) {
		cmp.Or(a.Log, slog.Default()).WarnContext(ctx, "agent workload didn't start",
			"launch", launch.LaunchID, "reason", err)
	}

	return result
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
