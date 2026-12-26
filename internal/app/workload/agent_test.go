// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/agentrun"
	domain "go.tbhb.dev/afakt/internal/domain/workload"
)

const claude = "claude"

func sameLocalOptions(left, right domain.LocalOptions) bool {
	return left.Image == right.Image && left.LLMProfile == right.LLMProfile &&
		left.Repository == right.Repository && slices.Equal(left.AllowPrivate, right.AllowPrivate)
}

func launch(prompt string) domain.AgentLaunch {
	return domain.AgentLaunch{
		LaunchID: "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz", Worker: "alpha", Harness: claude,
		LLMProfile: "claude-code:primary", ImageDigest: "sha256:" + strings.Repeat("a", 64),
		Prompt: prompt,
	}
}

// Safety: a launch starts at most one main process, and only if it's valid, with
// its prompt as one argument and nothing else from the launch in the command.
func TestAgentArguments(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		request := launch(rapid.StringOf(rapid.SampledFrom([]rune("a -\n\t'\"$;|&`\\é\x00"))).
			Draw(trial, "prompt"))
		wantOpts := domain.LocalOptions{
			Image:      domain.PrivateImage + "@" + request.ImageDigest,
			LLMProfile: request.LLMProfile,
		}

		var calls [][]string

		agent := workload.Agent{Run: func(
			_ context.Context, opts domain.LocalOptions, argv []string, _, _ io.Writer,
		) (string, int, error) {
			if !sameLocalOptions(opts, wantOpts) {
				trial.Fatalf("options: %+v", opts)
			}

			calls = append(calls, argv)

			return "id", 0, nil
		}}
		result := agent.Launch(context.Background(), request)

		if request.Validate() != nil {
			want := domain.AgentResult{
				LaunchID: request.LaunchID, Worker: request.Worker, Outcome: agentrun.Failed,
				Reason: "invalid-launch", WorkloadID: "", ExitCode: nil, Stdout: "", Stderr: "",
			}
			if calls != nil || result != want {
				trial.Fatalf("invalid launch: calls %q, result %+v", calls, result)
			}

			return
		}

		wantArgs := []string{claude, "-p", "--", request.Prompt}
		if len(calls) != 1 || !slices.Equal(calls[0], wantArgs) {
			trial.Fatalf("calls %q, want one with %q", calls, wantArgs)
		}

		if [3]string{result.LaunchID, result.Worker, result.WorkloadID} !=
			[3]string{
				request.LaunchID,
				request.Worker,
				"id",
			} || result.Outcome != agentrun.Succeeded {
			trial.Fatalf("result: %+v", result)
		}
	})
}

func TestAgentOneWordPrompt(t *testing.T) {
	t.Parallel()

	agent := workload.Agent{Run: func(
		_ context.Context, _ domain.LocalOptions, argv []string, _, _ io.Writer,
	) (string, int, error) {
		want := []string{claude, "-p", "--", "doctor"}
		if !slices.Equal(argv, want) {
			t.Fatalf("command = %q, want %q", argv, want)
		}

		return "id", 0, nil
	}}
	if result := agent.Launch(t.Context(), launch("doctor")); result.Outcome != agentrun.Succeeded {
		t.Fatalf("launch = %+v", result)
	}
}

const outLimit, errLimit = 256 << 10, 16 << 10

// Safety: however much output comes in whatever pieces, the result keeps a prefix
// of it, never changes a known exit status, and succeeds only when it's whole.
//
//nolint:funlen // The table of ends belongs beside the checks of each one.
func TestAgentCapture(t *testing.T) {
	t.Parallel()

	parent := t.Context()

	expired, cancel := context.WithDeadline(parent, time.Unix(0, 0))
	defer cancel()

	ends := []struct {
		code     int
		err      error
		deadline bool
		outcome  agentrun.Outcome
		reason   string
	}{
		{0, nil, false, agentrun.Succeeded, ""},
		{7, nil, false, agentrun.Failed, "harness-failed"},
		{0, domain.ErrFilesLeft, false, agentrun.Failed, "workload-not-removed"},
		{0, nil, true, agentrun.Succeeded, ""}, // The status arrived in time.
		{-1, domain.ErrNotStarted, false, agentrun.Failed, "workload-not-started"},
		{-1, io.ErrUnexpectedEOF, false, agentrun.Lost, "exit-unknown"},
		{-1, domain.ErrNotStarted, true, agentrun.TimedOut, "time-limit"},
	}

	rapid.Check(t, func(trial *rapid.T) {
		end := rapid.SampledFrom(ends).Draw(trial, "end")
		ctx := parent

		if end.deadline {
			ctx = expired
		}

		var outputs [2][]byte

		var log strings.Builder

		agent := workload.Agent{Log: slog.New(slog.NewTextHandler(&log, nil)), Run: func(
			_ context.Context, _ domain.LocalOptions, _ []string, stdout, stderr io.Writer,
		) (string, int, error) {
			outputs = writeAgentChunks(trial, [2]io.Writer{stdout, stderr})

			return "id", end.code, end.err
		}}
		result := agent.Launch(ctx, launch("go"))
		// The reason of a failed start goes to the log. The word below has none of it.
		unstarted := end.code < 0 && errors.Is(end.err, domain.ErrNotStarted)
		if strings.Contains(log.String(), domain.ErrNotStarted.Error()) != unstarted {
			trial.Fatalf("log of %v: %q", end.err, log.String())
		}

		checkAgentStatus(trial, result.ExitCode, end.code)
		truncated := checkAgentOutput(trial, result, outputs)

		outcome, reason := end.outcome, end.reason
		if truncated && end.code >= 0 {
			outcome, reason = agentrun.Failed, "output-too-large"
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

func checkAgentOutput(trial *rapid.T, result domain.AgentResult, outputs [2][]byte) bool {
	stdout, stderr := outputs[0], outputs[1]
	wantStdout, wantStderr := stdout[:min(len(stdout), outLimit)], stderr[:min(len(stderr), errLimit)]

	if result.Stdout != string(wantStdout) || result.Stderr != string(wantStderr) {
		trial.Fatalf("wrong output prefix: captured %d and %d bytes from %d and %d",
			len(result.Stdout), len(result.Stderr), len(stdout), len(stderr))
	}

	return len(stdout) > outLimit || len(stderr) > errLimit
}

func writeAgentChunks(trial *rapid.T, streams [2]io.Writer) [2][]byte {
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

func checkAgentStatus(trial *rapid.T, actual *int, want int) {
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
func TestAgentCancelled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())

	result := workload.Agent{Run: func(
		runCtx context.Context, _ domain.LocalOptions, _ []string, _, _ io.Writer,
	) (string, int, error) {
		cancel()

		if !errors.Is(runCtx.Err(), context.Canceled) {
			t.Fatalf("runner context = %v, want canceled", runCtx.Err())
		}

		return "id", -1, context.Canceled
	}}.Launch(ctx, launch("go"))

	if result.Outcome != agentrun.Lost || result.ExitCode != nil {
		t.Fatalf("%+v", result)
	}
}
