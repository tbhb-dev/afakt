// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"cmp"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	maxStdout = 256 << 10 // Bytes.
	maxStderr = 16 << 10
)

// RunMain runs argv as the main process of a new workload, copies its input and output,
// and removes the workload. With a bundle, argv starts in a checkout of it. RunMain writes
// serially to each stream and finishes writing before returning. The exit status is -1 if
// unknown. With a known status, an error means removal is unconfirmed. Without a status,
// [workload.ErrNotStarted] says that no process ran, and [workload.ErrNotCheckedOut]
// that argv didn't start.
type RunMain func(
	ctx context.Context, opts workload.LocalOptions, bundle *workload.Bundle,
	argv []string, stdin io.Reader, stdout, stderr io.Writer,
) (string, int, error)

// Runner runs coding agents in workloads.
type Runner struct {
	Run RunMain
	// Repository gets a bundle of the commit that a launch names. The caller closes it.
	//exhaustruct:optional
	Repository func(
		ctx context.Context, launchID, commit string,
	) (workload.BundleInfo, io.ReadSeekCloser, error)
	// Log gets the reason of a failed start. Nil uses the default logger.
	//exhaustruct:optional
	Log *slog.Logger
}

// Launch runs the agent of a launch once. The caller has validated the launch, and
// its context controls the working time.
func (r Runner) Launch(ctx context.Context, launch agent.Launch) agent.Result {
	result := agent.Result{
		LaunchID: launch.LaunchID, Worker: launch.Worker, Outcome: "",
		Reason: "", WorkloadID: "", ExitCode: nil, Stdout: "", Stderr: "",
	}

	var bundle *workload.Bundle

	if launch.RepositoryCommit != "" {
		info, data, err := r.Repository(ctx, launch.LaunchID, launch.RepositoryCommit)
		if err != nil {
			return r.withoutRepository(ctx, result, err)
		}
		defer func() { _ = data.Close() }()

		bundle = &workload.Bundle{BundleInfo: info, Data: data}
	}

	// Keep one extra byte from each stream to detect overflow.
	stdout := make(output, 0, maxStdout+1)
	stderr := make(output, 0, maxStderr+1)
	workloadID, code, err := r.Run(ctx,
		workload.LocalOptions{
			Image:      workload.PrivateImage + "@" + launch.ImageDigest,
			LLMProfile: launch.LLMProfile,
			Worker:     launch.Worker,
		},
		bundle, claudeCommand(), strings.NewReader(launch.Prompt), &stdout, &stderr)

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
		cmp.Or(r.Log, slog.Default()).WarnContext(ctx, "agent workload didn't start",
			"launch", launch.LaunchID, "reason", err)
	}

	return result
}

// withoutRepository ends a launch before its workload starts.
func (r Runner) withoutRepository(
	ctx context.Context, result agent.Result, err error,
) agent.Result {
	result.Outcome, result.Reason = agent.Failed, "repository-unavailable"
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		result.Outcome, result.Reason = agent.TimedOut, "time-limit"
	}

	cmp.Or(r.Log, slog.Default()).WarnContext(ctx, "no repository for an agent launch",
		"launch", result.LaunchID, "reason", err)

	return result
}

// claudeCommand runs Claude Code once, with the prompt from its standard input. It uses
// its tools without asking, because the workload is its sandbox. It starts none of the
// MCP servers that a repository names.
func claudeCommand() []string {
	return []string{
		// Without a limit, it waits for its background tasks before it ends.
		"env", "CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0",
		"claude", "-p", "--dangerously-skip-permissions",
		"--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`,
	}
}

// output fills a fixed-size buffer, then drains without calling another writer.
type output []byte

func (o *output) Write(data []byte) (int, error) {
	kept := min(len(data), cap(*o)-len(*o))
	*o = append(*o, data[:kept]...)

	return len(data), nil
}

func conclude(ctx context.Context, code int, err error, truncated bool) (agent.Outcome, string) {
	switch {
	case code < 0:
		return withoutStatus(ctx, err)
	case truncated:
		return agent.Failed, "output-too-large"
	case err != nil:
		return agent.Failed, "workload-not-removed"
	case code != 0:
		return agent.Failed, "harness-failed"
	default:
		return agent.Succeeded, ""
	}
}

// withoutStatus is for a launch whose harness gave no exit status.
func withoutStatus(ctx context.Context, err error) (agent.Outcome, string) {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return agent.TimedOut, "time-limit"
	case errors.Is(err, workload.ErrNotStarted):
		return agent.Failed, "workload-not-started"
	case errors.Is(err, workload.ErrNotCheckedOut):
		return agent.Failed, "repository-not-copied"
	default:
		return agent.Lost, "exit-unknown"
	}
}
