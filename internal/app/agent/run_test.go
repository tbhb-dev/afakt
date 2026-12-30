// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/agent"
	domain "go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const timeLimit, exitUnknown = "time-limit", "exit-unknown"

const claude, harnessFailed = "claude", "harness-failed"

// gone is the lookup of a computer that doesn't have the workload anymore.
// openSlot is a slot that nothing else wants.
type openSlot struct{}

func (openSlot) Take(context.Context) error { return nil }

// takenSlot is one that stays taken until the launch gives up.
type takenSlot struct{}

func (takenSlot) Take(ctx context.Context) error {
	<-ctx.Done()

	return errors.Join(ctx.Err())
}

func gone(context.Context, string) (workload.LocalView, error) {
	return workload.LocalView{}, fs.ErrNotExist
}

func sameLocalOptions(left, right workload.LocalOptions) bool {
	return left.Image == right.Image && left.LLMProfile == right.LLMProfile &&
		left.Repository == right.Repository && slices.Equal(left.AllowPrivate, right.AllowPrivate)
}

func launch(prompt string) domain.Launch {
	return domain.Launch{
		LaunchID: "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz", Worker: "alpha", Harness: claude,
		LLMProfile: profile, ImageDigest: "sha256:" + strings.Repeat("a", 64),
		Prompt: prompt, TimeLimitSeconds: 60,
	}
}

// wantCommand is the command of a harness for a launch with this model and effort.
func wantCommand(harness, model, effort string) ([]string, domain.Outcome) {
	argv := []string{
		"env", "CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0",
		claude, "-p", "--dangerously-skip-permissions",
		"--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`,
	}
	option, last, outcome := "--model", []string{}, domain.Succeeded

	switch harness {
	case domain.Agy:
		argv = agyCommand()
		outcome = domain.Failed // It writes no event either.
	case domain.Codex:
		argv = []string{
			"codex", "exec", "--json", "--skip-git-repo-check", "--ignore-user-config",
			"--dangerously-bypass-approvals-and-sandbox",
		}
		// The run below writes no event, so Codex didn't finish its turn.
		option, last, outcome = "-m", []string{"-"}, domain.Failed
	}

	if model != "" {
		argv = append(argv, option, model)
	}

	if effort != "" {
		argv = append(argv, "--effort", effort)
	}

	return append(argv, last...), outcome
}

// promptOf returns the prompt that a harness reads from this input. agy gets it in one line
// of JSON, and the others get it as it is.
func promptOf(harness string, input []byte) string {
	if harness != domain.Agy {
		return string(input)
	}

	var event struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}

	line, ended := bytes.CutSuffix(input, []byte("\n"))
	if !ended || bytes.ContainsRune(line, '\n') || json.Unmarshal(line, &event) != nil {
		return ""
	}

	return event.Message.Content
}

// Safety: a valid launch starts one main process, which gets the prompt as its input and
// only its model and effort in the command when it has no list.
func TestRunnerArguments(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		request := launch(strings.Repeat(
			rapid.StringOf(rapid.SampledFrom([]rune("a -\n\t'\"$;|&`\\é\x00"))).
				Filter(func(prompt string) bool { return launch(prompt).Validate() == nil }).
				Draw(trial, "prompt"), rapid.IntRange(1, 2000).Draw(trial, "repeats"),
		))
		request.Harness = rapid.SampledFrom([]string{claude, domain.Codex, domain.Agy}).
			Draw(trial, "harness")
		request.LLMProfile = map[string]string{
			claude: profile, domain.Codex: codexProfile, domain.Agy: agyProfile,
		}[request.Harness]
		request.Model = rapid.SampledFrom([]string{"", "opus[1m]", "gpt-5.4"}).Draw(trial, "model")
		request.Effort = rapid.SampledFrom([]string{"", "low", "max"}).Draw(trial, "effort")
		wantOpts := workload.LocalOptions{
			Image:      workload.PrivateImage + "@" + request.ImageDigest,
			LLMProfile: request.LLMProfile,
		}

		var calls [][]string

		runner := agent.Runner{Slot: openSlot{}, View: gone, Run: func(
			_ context.Context, opts workload.LocalOptions, bundle *workload.BundleInfo,
			data io.ReadSeeker, argv []string,
			stdin io.Reader, _, _ io.Writer,
		) (string, int, error) {
			input, err := io.ReadAll(stdin)
			if err != nil || promptOf(request.Harness, input) != request.Prompt ||
				!sameLocalOptions(opts, wantOpts) ||
				bundle != nil || data != nil {
				trial.Fatalf("options %+v, input of %d bytes: %v", opts, len(input), err)
			}

			calls = append(calls, argv)

			return "id", 0, nil
		}}
		result := runner.Launch(context.Background(), request)

		wantArgs, wantOutcome := wantCommand(request.Harness, request.Model, request.Effort)
		if len(calls) != 1 || !slices.Equal(calls[0], wantArgs) {
			trial.Fatalf("calls %q, want one with %q", calls, wantArgs)
		}

		if [3]string{result.LaunchID, result.Worker, result.WorkloadID} !=
			[3]string{
				request.LaunchID,
				request.Worker,
				"id",
			} || result.Outcome != wantOutcome {
			trial.Fatalf("result: %+v", result)
		}
	})
}

const outLimit, errLimit = 256 << 10, 16 << 10

const outputTooLarge = "output-too-large"

// Safety: however much output comes in whatever pieces, the result keeps a prefix
// of it, never changes a known exit status, and fails for excess bytes only in the answer.
//
//nolint:funlen // The table of ends belongs beside the checks of each one.
func TestRunnerCapture(t *testing.T) {
	t.Parallel()

	parent := t.Context()

	expired, cancel := context.WithDeadline(parent, time.Unix(0, 0))
	defer cancel()

	ends := []struct {
		code     int
		err      error
		deadline bool
		outcome  domain.Outcome
		reason   string
	}{
		{0, nil, false, domain.Succeeded, ""},
		{7, nil, false, domain.Failed, harnessFailed},
		{0, workload.ErrFilesLeft, false, domain.Failed, "workload-not-removed"},
		{0, nil, true, domain.Succeeded, ""}, // The status arrived in time.
		{-1, workload.ErrNotStarted, false, domain.Failed, "workload-not-started"},
		{-1, io.ErrUnexpectedEOF, false, domain.Lost, exitUnknown},
		{-1, workload.ErrNotStarted, true, domain.TimedOut, timeLimit},
		{-1, workload.ErrNotCheckedOut, false, domain.Failed, "repository-not-copied"},
		{-1, workload.ErrNotCheckedOut, true, domain.TimedOut, timeLimit},
	}

	rapid.Check(t, func(trial *rapid.T) {
		end := rapid.SampledFrom(ends).Draw(trial, "end")
		ctx := parent

		if end.deadline {
			ctx = expired
		}

		var outputs [2][]byte

		var log strings.Builder

		runner := agent.Runner{
			Slot: openSlot{},
			View: gone,
			Log:  slog.New(slog.NewTextHandler(&log, nil)),
			Run: func(
				_ context.Context, _ workload.LocalOptions, _ *workload.BundleInfo, _ io.ReadSeeker, _ []string,
				_ io.Reader, stdout, stderr io.Writer,
			) (string, int, error) {
				outputs = writeChunks(trial, [2]io.Writer{stdout, stderr})

				return "id", end.code, end.err
			},
		}
		result := runner.Launch(ctx, launch("go"))
		// The reason of a failed start goes to the log. The word below has none of it.
		unstarted := errors.Is(end.err, workload.ErrNotStarted) ||
			errors.Is(end.err, workload.ErrNotCheckedOut)
		if strings.Contains(log.String(), fmt.Sprint(end.err)) != unstarted {
			trial.Fatalf("log of %v: %q", end.err, log.String())
		}

		checkStatus(trial, result.ExitCode, end.code)
		truncated := checkOutput(trial, result, outputs)

		outcome, reason := end.outcome, end.reason
		if truncated && end.code >= 0 {
			outcome, reason = domain.Failed, outputTooLarge
		}

		if result.Outcome != outcome || result.Reason != reason {
			trial.Fatalf(
				"outcome %s, reason %q, want %s and %q",
				result.Outcome,
				result.Reason,
				outcome,
				reason,
			)
		}
	})
}

// Claude can report many refusals. Only the length of the answer can fail the run.
func TestClaudeOutputLimits(t *testing.T) {
	t.Parallel()

	for _, size := range []int{errLimit, errLimit + 1} {
		for _, answer := range []int{outLimit, outLimit + 1} {
			runner := agent.Runner{Slot: openSlot{}, View: gone, Run: func(
				_ context.Context, _ workload.LocalOptions, _ *workload.BundleInfo, _ io.ReadSeeker,
				_ []string, _ io.Reader, stdout, stderr io.Writer,
			) (string, int, error) {
				_, _ = io.WriteString(stderr, strings.Repeat("e", size))
				_, _ = io.WriteString(stdout, strings.Repeat("a", answer))

				return "id", 0, nil
			}}
			request := launch("go")
			request.HarnessSettings.AllowedCommands = []domain.AllowedCommand{}
			result := runner.Launch(t.Context(), request)
			outcome, reason := domain.Succeeded, ""

			if answer > outLimit {
				outcome, reason = domain.Failed, outputTooLarge
			}

			if len(result.Stderr) != errLimit || result.Outcome != outcome ||
				result.Reason != reason {
				t.Errorf(
					"answer %d, diagnostics %d: %s, %s",
					answer,
					size,
					result.Outcome,
					result.Reason,
				)
			}
		}
	}
}

func checkOutput(trial *rapid.T, result domain.Result, outputs [2][]byte) bool {
	stdout, stderr := outputs[0], outputs[1]
	wantStdout, wantStderr := stdout[:min(len(stdout), outLimit)], stderr[:min(len(stderr), errLimit)]

	if result.Stdout != string(wantStdout) || result.Stderr != string(wantStderr) {
		trial.Fatalf("wrong output prefix: captured %d and %d bytes from %d and %d",
			len(result.Stdout), len(result.Stderr), len(stdout), len(stderr))
	}

	return len(stdout) > outLimit
}

func writeChunks(trial *rapid.T, streams [2]io.Writer) [2][]byte {
	const markers = "abcdefghijkl"

	var outputs [2][]byte

	channels := rapid.SliceOfN(rapid.IntRange(0, 1), 0, len(markers)).Draw(trial, "channels")
	sizes := rapid.SampledFrom(
		[]int{0, 1, errLimit - 1, errLimit, errLimit + 1, outLimit - 1, outLimit, outLimit + 1},
	)
	lengths := rapid.SliceOfN(sizes, len(channels), len(channels)).Draw(trial, "lengths")

	for i, channel := range channels {
		chunk := []byte(strings.Repeat(markers[i:i+1], lengths[i]))
		written, err := streams[channel].Write(chunk)

		if err != nil || written != len(chunk) {
			trial.Fatalf(
				"the output wasn't drained: wrote %d of %d bytes, err %v",
				written,
				len(chunk),
				err,
			)
		}

		outputs[channel] = append(outputs[channel], chunk...)
	}

	return outputs
}

func checkStatus(trial *rapid.T, actual *int, want int) {
	if want < 0 {
		if actual != nil {
			trial.Fatalf("unknown exit status recorded as %d", *actual)
		}

		return
	}

	if actual == nil || *actual != want {
		trial.Fatalf("exit status = %v, want %d", actual, want)
	}
}

// A run that gives nobody a status, after its context was canceled, is lost.
func TestRunnerCancelled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())

	result := agent.Runner{Slot: openSlot{}, View: gone, Run: func(
		runCtx context.Context, _ workload.LocalOptions, _ *workload.BundleInfo, _ io.ReadSeeker, _ []string,
		_ io.Reader, _, _ io.Writer,
	) (string, int, error) {
		cancel()

		if !errors.Is(runCtx.Err(), context.Canceled) {
			t.Fatalf("runner context = %v, want canceled", runCtx.Err())
		}

		return "id", -1, context.Canceled
	}}.Launch(ctx, launch("go"))

	if result.Outcome != domain.Lost || result.ExitCode != nil {
		t.Fatalf("%+v", result)
	}
}

// runEnd is how one run of a main process ends.
type runEnd struct {
	launch int // Its context: live, canceled, or expired.
	code   int
	reason string
}

// lookup is what a computer says about a workload, and what that means.
type lookup struct {
	id      string
	err     error
	warning string // Empty means that the workload is gone.
}

// Safety: a run that timed out or got lost says that its workload may still run, unless the
// lookup says that the workload is gone. No other run says so. The lookup gets a context
// that hasn't ended, also after the launch's has.
func TestRunnerLeftover(t *testing.T) {
	t.Parallel()

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	expired, stop := context.WithDeadline(t.Context(), time.Unix(0, 0))
	defer stop()

	contexts := []context.Context{t.Context(), canceled, expired}

	rapid.Check(t, func(trial *rapid.T) {
		end := rapid.SampledFrom([]runEnd{
			{0, 0, ""},
			{2, 7, harnessFailed},
			{0, -1, exitUnknown},
			{1, -1, exitUnknown},
			{2, -1, timeLimit},
		}).Draw(trial, "end")
		found := rapid.SampledFrom([]lookup{
			{"", fs.ErrNotExist, ""},
			{"id", nil, "agent workload remains after launch"},
			{"", io.ErrUnexpectedEOF, "agent workload removal could not be confirmed"},
			{"id", fs.ErrNotExist, "agent workload removal could not be confirmed"},
		}).Draw(trial, "lookup")
		workloadID := rapid.SampledFrom([]string{"", "id"}).Draw(trial, "workload")

		checkLeftover(contexts[end.launch], trial, end, workloadID, found)
	})
}

func checkLeftover(
	launchCtx context.Context, trial *rapid.T, end runEnd, workloadID string, found lookup,
) {
	var log strings.Builder

	asked := []string{}
	result := agent.Runner{
		Slot: openSlot{},
		Log:  slog.New(slog.NewTextHandler(&log, nil)),
		View: func(ctx context.Context, id string) (workload.LocalView, error) {
			if ctx.Err() != nil {
				trial.Fatalf("lookup with an ended context: %v", ctx.Err())
			}

			asked = append(asked, id)

			var view workload.LocalView

			view.ID = found.id

			return view, found.err
		},
		Run: func(
			_ context.Context, _ workload.LocalOptions, _ *workload.BundleInfo, _ io.ReadSeeker,
			_ []string, _ io.Reader, _, _ io.Writer,
		) (string, int, error) {
			return workloadID, end.code, nil
		},
	}.Launch(launchCtx, launch("secret prompt"))

	// Only a run without an exit status gets a lookup, and only with a workload.
	lookups, reason, warning := []string{}, end.reason, ""
	if end.code < 0 && workloadID != "" {
		lookups, warning = []string{workloadID}, found.warning
	}

	if warning != "" {
		reason += "-workload-may-still-run"
	}

	if result.Reason != reason || !slices.Equal(asked, lookups) {
		trial.Fatalf("reason %q, want %q, after lookups of %q", result.Reason, reason, asked)
	}

	if (log.Len() > 0) != (warning != "") || !strings.Contains(log.String(), warning) ||
		strings.Contains(log.String(), "secret prompt") {
		trial.Fatalf("log: %s", &log)
	}
}

// Liveness: a lookup that hangs ends after five seconds, and the workload then may still run.
func TestRunnerLeftoverHang(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		began := time.Now()
		result := agent.Runner{
			Slot: openSlot{},
			Log:  slog.New(slog.DiscardHandler),
			View: func(ctx context.Context, _ string) (workload.LocalView, error) {
				<-ctx.Done()

				return workload.LocalView{}, context.Cause(ctx)
			},
			Run: func(
				_ context.Context, _ workload.LocalOptions, _ *workload.BundleInfo, _ io.ReadSeeker,
				_ []string, _ io.Reader, _, _ io.Writer,
			) (string, int, error) {
				return "id", -1, io.ErrUnexpectedEOF
			},
		}.Launch(t.Context(), launch("go"))

		if took := time.Since(began); took != 5*time.Second ||
			result.Reason != "exit-unknown-workload-may-still-run" {
			t.Errorf("reason %q after %v", result.Reason, took)
		}
	})
}

// data is a bundle's file that notes its end.
type data struct {
	*strings.Reader

	closed *bool
}

func (d data) Close() error {
	*d.closed = true

	return nil
}

// Safety: a launch with a repository gets the bundle of its commit, or no workload.
func TestRunnerRepository(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		limit  time.Duration
		err    error
		runs   int
		reason string
	}{
		{time.Hour, nil, 1, ""},
		{time.Hour, io.ErrUnexpectedEOF, 0, "repository-unavailable"},
		{0, context.DeadlineExceeded, 0, timeLimit},
	} {
		checkRepository(t, test.limit, test.err, test.runs, test.reason)
	}
}

// checkRepository launches with a repository whose download ends with failure.
func checkRepository(
	t *testing.T, limit time.Duration, failure error, wantRuns int, reason string,
) {
	t.Helper()

	request := launch("prompt")
	request.RepositoryCommit = strings.Repeat("a", 40)

	var (
		log    strings.Builder
		runs   int
		closed bool
	)

	ctx, cancel := context.WithTimeout(t.Context(), limit)
	result := agent.Runner{
		Slot: openSlot{},
		View: gone,
		Log:  slog.New(slog.NewTextHandler(&log, nil)),
		Repository: func(
			_ context.Context, launchID, commit string,
		) (workload.BundleInfo, io.ReadSeekCloser, error) {
			var info workload.BundleInfo

			info.Source = commit

			asked := [2]string{launchID, commit}
			if asked != [2]string{request.LaunchID, request.RepositoryCommit} {
				t.Errorf("asked for %q of %q", commit, launchID)
			}

			return info, data{strings.NewReader("bundle"), &closed}, failure
		},
		Run: func(
			_ context.Context, _ workload.LocalOptions, bundle *workload.BundleInfo,
			data io.ReadSeeker, _ []string, _ io.Reader, _, _ io.Writer,
		) (string, int, error) {
			runs++

			if bundle == nil || bundle.Source != request.RepositoryCommit || data == nil || closed {
				t.Errorf("ran with %+v, closed: %t", bundle, closed)
			}

			return "id", 0, nil
		},
	}.Launch(ctx, request)

	cancel()

	if result.Reason != reason || runs != wantRuns || closed != (failure == nil) ||
		strings.Contains(log.String(), request.LaunchID) != (failure != nil) {
		t.Errorf("%+v after %d runs, closed: %t, and logged %q", result, runs, closed, &log)
	}
}

// A launch that never gets the worker's slot starts no machine.
func TestLaunchWithoutSlot(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// Without a Run, a launch that went on would panic.
	result := agent.Runner{Slot: takenSlot{}, View: gone, Run: nil}.Launch(ctx, launch("x"))
	if result.Outcome != domain.Failed || result.Reason != domain.WorkloadNotStarted {
		t.Errorf("%+v", result)
	}
}
