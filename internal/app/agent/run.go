// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"io/fs"
	"log/slog"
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
		bundle, data, harness.argv, harness.stdin, harness.stdout, harness.stderr)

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

// harness is one run of a coding agent: its command, its input, and where its output goes.
type harness struct {
	argv           []string
	stdin          io.Reader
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

	switch launch.Harness {
	case agent.Codex:
		return codex(launch.Model, launch.Effort, commands, launch.Prompt)
	case agent.Agy:
		return agy(launch.Model, launch.Effort, launch.Prompt) // It takes no list.
	default:
		return claude(launch.Model, launch.Effort, commands, launch.Prompt)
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

// output fills a fixed-size buffer, then drains without calling another writer.
type output []byte

func (o *output) Write(data []byte) (int, error) {
	kept := min(len(data), cap(*o)-len(*o))
	*o = append(*o, data[:kept]...)

	return len(data), nil
}

// maxLine is the longest line of events that is read. Codex has no limit of its own,
// and one line has the whole output of a command. The longest answer that a result keeps
// fits, also when JSON makes 6 bytes of each of its bytes.
const maxLine = 2 << 20 // Bytes.

// lines gives each line of a harness's events to read, which mustn't keep it. It holds at
// most one line, skips a line over maxLine, and never fails a write.
type lines struct {
	read func([]byte)
	line []byte // The start of a line that hasn't ended.
	skip bool   // That line is over maxLine, so its rest goes too.
}

func (l *lines) Write(data []byte) (int, error) {
	written := len(data)

	for {
		part, rest, ended := bytes.Cut(data, []byte{'\n'})

		l.skip = l.skip || len(l.line)+len(part) > maxLine
		if !l.skip {
			l.line = append(l.line, part...)
		}

		if !ended {
			return written, nil
		}

		if !l.skip {
			l.read(l.line)
		}

		l.line, l.skip, data = l.line[:0], false, rest
	}
}

// eventReport is the report of a harness whose standard output is events. The reason of a
// failure comes first in standard error, or nobody would see why the run failed.
func eventReport(answer, failure string, stderr output, complete bool) report {
	said := failure + string(stderr)

	return report{
		stdout:     answer[:min(len(answer), maxStdout)],
		stderr:     said[:min(len(said), maxStderr)],
		truncated:  len(answer) > maxStdout,
		unfinished: !complete,
	}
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
