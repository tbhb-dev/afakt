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

const removalCheck = 5 * time.Second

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

// Slot is the one slot of a named worker, which a launch shares with the starts from the
// server.
type Slot interface {
	// Take waits for the slot. Only the end of ctx gives an error.
	Take(ctx context.Context) error
}

// Runner runs coding agents in workloads.
type Runner struct {
	// Slot is taken before any machine of a launch starts.
	Slot Slot
	Run  RunMain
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

	err := r.Slot.Take(ctx)
	if err != nil {
		result.Outcome, result.Reason = withoutStatus(ctx, errors.Join(err, workload.ErrNotStarted))

		return result
	}

	if launch.RepositoryCommit != "" {
		info, file, err := r.Repository(ctx, launch.LaunchID, launch.RepositoryCommit)
		if err != nil {
			return r.withoutRepository(ctx, result, err)
		}
		defer func() { _ = file.Close() }()

		bundle, data = &info, file
	}

	argv, stdin := commandOf(launch)
	reader := NewOutputReader(launch.Harness)
	workloadID, code, err := r.Run(ctx,
		workload.LocalOptions{
			Image:      workload.PrivateImage + "@" + launch.ImageDigest,
			LLMProfile: launch.LLMProfile,
			Worker:     launch.Worker,
		},
		bundle, data, argv, stdin, reader.Stdout(), reader.Stderr())

	result.WorkloadID = workloadID
	said := reader.Report()
	result.Stdout = said.Stdout
	result.Stderr = said.Stderr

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

// commandOf returns the command of the harness that a validated launch names, and its
// input.
func commandOf(launch agent.Launch) ([]string, io.Reader) {
	var commands string
	if list := launch.CommandList(); list != "" {
		commands = "AFAKT_ALLOWED_COMMANDS=" + list
	}

	prompt := strings.NewReader(launch.Prompt)

	switch launch.Harness {
	case agent.Codex:
		return codexCommand(launch.Model, launch.Effort, commands), prompt
	case agent.Agy:
		return agyCommand(launch.Model, launch.Effort), agyInput(launch.Prompt) // It takes no list.
	default:
		return claudeCommand(launch.Model, launch.Effort, commands), prompt
	}
}

// chosen adds the options for the model and effort that a launch names. All harnesses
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

func conclude(ctx context.Context, code int, err error, said Report) (agent.Outcome, string) {
	switch {
	case code < 0:
		return withoutStatus(ctx, err)
	case said.Truncated:
		return agent.Failed, agent.OutputTooLarge
	case err != nil:
		return agent.Failed, agent.WorkloadNotRemoved
	case code != 0, said.Unfinished:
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
