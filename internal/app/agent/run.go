// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"cmp"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	maxStdout = 256 << 10 // Bytes.
	maxStderr = 16 << 10

	removalCheck = 5 * time.Second
)

// RunMain runs argv as the main process of a new workload, copies its input and output,
// and removes the workload. With a bundle, whose bytes are data, argv starts in a checkout
// of it. RunMain writes serially to each stream and finishes writing before returning. The
// exit status is -1 if unknown. With a known status, an error means removal is
// unconfirmed. Without a status, [workload.ErrNotStarted] says that no process ran, and
// [workload.ErrNotCheckedOut] that argv didn't start.
type RunMain func(
	ctx context.Context, opts workload.LocalOptions, bundle *workload.BundleInfo,
	data io.ReadSeeker, argv []string, stdin io.Reader, stdout, stderr io.Writer,
) (string, int, error)

// Runner runs coding agents in workloads.
type Runner struct {
	Run RunMain
	// View looks up a local workload by its ID, and returns an error matching
	// [fs.ErrNotExist] for an absent one.
	View func(context.Context, string) (workload.LocalView, error)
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

	var (
		bundle *workload.BundleInfo
		data   io.ReadSeeker
	)

	if launch.RepositoryCommit != "" {
		info, file, err := r.Repository(ctx, launch.LaunchID, launch.RepositoryCommit)
		if err != nil {
			return r.withoutRepository(ctx, result, err)
		}
		defer func() { _ = file.Close() }()

		bundle, data = &info, file
	}

	harness := harnessOf(launch)
	workloadID, code, err := r.Run(ctx,
		workload.LocalOptions{
			Image:      workload.PrivateImage + "@" + launch.ImageDigest,
			LLMProfile: launch.LLMProfile,
			Worker:     launch.Worker,
		},
		bundle, data, harness.argv, strings.NewReader(launch.Prompt),
		harness.stdout, harness.stderr)

	result.WorkloadID = workloadID
	said := harness.read()
	result.Stdout = said.stdout
	result.Stderr = said.stderr

	if code >= 0 {
		result.ExitCode = &code
	}

	result.Outcome, result.Reason = conclude(ctx, code, err, said)

	// The result holds only a stable word, so this log has why the agent
	// didn't start, and whether its workload is still there.
	if errors.Is(err, workload.ErrNotStarted) || errors.Is(err, workload.ErrNotCheckedOut) {
		cmp.Or(r.Log, slog.Default()).WarnContext(ctx, "agent workload didn't start",
			"launch", launch.LaunchID, "reason", err)
	}

	r.checkRemoval(ctx, &result)

	return result
}

// checkRemoval marks the reason of a run whose workload it can't confirm to be gone.
func (r Runner) checkRemoval(ctx context.Context, result *agent.Result) {
	if result.WorkloadID == "" ||
		(result.Outcome != agent.TimedOut && result.Outcome != agent.Lost) {
		return
	}

	probe, stop := context.WithTimeout(context.WithoutCancel(ctx), removalCheck)
	defer stop()

	view, err := r.View(probe, result.WorkloadID)
	log := cmp.Or(r.Log, slog.Default()).With("workload", result.WorkloadID)

	switch {
	case err == nil:
		log.WarnContext(probe, "agent workload remains after launch")
	case view.ID != "" || !errors.Is(err, fs.ErrNotExist):
		log.WarnContext(probe, "agent workload removal could not be confirmed")
	default:
		return
	}

	result.Reason += agent.MayStillRun
}

// withoutRepository ends a launch before its workload starts.
func (r Runner) withoutRepository(
	ctx context.Context, result agent.Result, err error,
) agent.Result {
	result.Outcome, result.Reason = agent.Failed, agent.RepositoryUnavailable
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		result.Outcome, result.Reason = agent.TimedOut, agent.TimeLimitReached
	}

	cmp.Or(r.Log, slog.Default()).WarnContext(ctx, "no repository for an agent launch",
		"launch", result.LaunchID, "reason", err)

	return result
}

// harness is one run of a coding agent: its command, and where its output goes.
type harness struct {
	argv           []string
	stdout, stderr io.Writer
	read           func() report // Call it after the run.
}

// report is what the output of a harness says.
type report struct {
	stdout, stderr string // The result's, within its limits.
	truncated      bool   // The output was over a limit that fails the launch.
	unfinished     bool   // The harness didn't say that it finished its work.
}

// harnessOf returns a run of the harness that a validated launch names.
func harnessOf(launch agent.Launch) harness {
	var commands string
	if list := launch.CommandList(); list != "" {
		commands = "AFAKT_ALLOWED_COMMANDS=" + list
	}

	if launch.Harness == agent.Codex {
		return codex(launch.Model, launch.Effort, commands)
	}

	return claude(launch.Model, launch.Effort, commands)
}

// chosen adds the options for the model and effort that a launch names. Both harnesses
// call the option for effort --effort.
func chosen(argv []string, modelOption, model, effort string) []string {
	if model != "" {
		argv = append(argv, modelOption, model)
	}

	if effort != "" {
		argv = append(argv, "--effort", effort)
	}

	return argv
}

// output fills a fixed-size buffer, then drains without calling another writer.
type output []byte

func (o *output) Write(data []byte) (int, error) {
	kept := min(len(data), cap(*o)-len(*o))
	*o = append(*o, data[:kept]...)

	return len(data), nil
}

func conclude(ctx context.Context, code int, err error, said report) (agent.Outcome, string) {
	switch {
	case code < 0:
		return withoutStatus(ctx, err)
	case said.truncated:
		return agent.Failed, agent.OutputTooLarge
	case err != nil:
		return agent.Failed, agent.WorkloadNotRemoved
	case code != 0, said.unfinished:
		return agent.Failed, agent.HarnessFailed
	default:
		return agent.Succeeded, ""
	}
}

// withoutStatus is for a launch whose harness gave no exit status.
func withoutStatus(ctx context.Context, err error) (agent.Outcome, string) {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return agent.TimedOut, agent.TimeLimitReached
	case errors.Is(err, workload.ErrNotStarted):
		return agent.Failed, agent.WorkloadNotStarted
	case errors.Is(err, workload.ErrNotCheckedOut):
		return agent.Failed, agent.RepositoryNotCopied
	default:
		return agent.Lost, agent.ExitUnknown
	}
}
