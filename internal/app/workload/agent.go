// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"bytes"
	"context"
	"errors"
	"io"

	"go.tbhb.dev/afakt/internal/domain/agentrun"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// What a result keeps of each output, in bytes.
const (
	maxStdout = 256 << 10
	maxStderr = 16 << 10
)

// RunMain runs argv as the main process of a new workload, copies its output, and
// removes the workload. The exit status is -1 if nobody knows it. With a known
// status, an error means that the removal isn't confirmed. Without one,
// [workload.ErrNotStarted] says that the process certainly didn't run.
type RunMain func(
	ctx context.Context, opts workload.LocalOptions, argv []string, stdout, stderr io.Writer,
) (string, int, error)

// Agent runs coding agents in workloads.
type Agent struct {
	Run RunMain
	// Limit returns a writer that passes on the first limit bytes and drops the
	// rest, as files.Limit does.
	Limit func(to io.Writer, limit int) io.Writer
}

// Launch runs the agent of launch once, and says how that ended. The end of ctx
// stops it, and a deadline makes that a time-out.
func (a Agent) Launch(ctx context.Context, launch workload.AgentLaunch) workload.AgentResult {
	result := workload.AgentResult{
		LaunchID: launch.LaunchID, Worker: launch.Worker, Outcome: agentrun.Failed,
		Reason: "invalid-launch", WorkloadID: "", ExitCode: nil, Stdout: "", Stderr: "",
	}
	if launch.Validate() != nil {
		return result
	}

	var stdout, stderr bytes.Buffer

	// One byte more than the result keeps shows that there was more.
	workloadID, code, err := a.Run(ctx,
		workload.LocalOptions{
			Image:      workload.PrivateImage + "@" + launch.ImageDigest,
			LLMProfile: launch.LLMProfile,
		},
		[]string{"claude", "-p", launch.Prompt},
		a.Limit(&stdout, maxStdout+1), a.Limit(&stderr, maxStderr+1))

	result.WorkloadID = workloadID
	result.Stdout, result.Stderr = string(stdout.Next(maxStdout)), string(stderr.Next(maxStderr))

	if code >= 0 {
		result.ExitCode = &code
	}

	result.Outcome, result.Reason = conclude(ctx, code, err, stdout.Len()+stderr.Len() > 0)

	return result
}

func conclude(
	ctx context.Context, code int, err error, truncated bool,
) (agentrun.Outcome, string) {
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
