// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/agentrun"
	domain "go.tbhb.dev/afakt/internal/domain/workload"
)

func launch(prompt string) domain.AgentLaunch {
	return domain.AgentLaunch{
		LaunchID: "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz", Worker: "alpha", Harness: "claude",
		LLMProfile: "claude-code:primary", ImageDigest: "sha256:" + strings.Repeat("a", 64),
		Prompt: prompt,
	}
}

// Safety: a launch starts at most one main process, and only if it's valid, with
// its prompt as one argument and nothing else from the launch in the command.
func TestAgentArguments(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(t *rapid.T) {
		request := launch(rapid.StringOf(rapid.SampledFrom([]rune("a -\n\t'\"$;|&`\\é\x00"))).
			Draw(t, "prompt"))

		var calls [][]string

		agent := workload.Agent{Run: func(
			_ context.Context, opts domain.LocalOptions, argv []string, _, _ io.Writer,
		) (string, int, error) {
			want := domain.LocalOptions{
				Image:      domain.PrivateImage + "@" + request.ImageDigest,
				LLMProfile: request.LLMProfile,
			}
			if opts != want {
				t.Fatalf("options: %+v", opts)
			}

			calls = append(calls, argv)

			return "id", 0, nil
		}}
		result := agent.Launch(context.Background(), request)

		if request.Validate() != nil {
			if calls != nil || result.Outcome != agentrun.Failed || result.Reason != "invalid-launch" {
				t.Fatalf("invalid launch ran: %q, %+v", calls, result)
			}

			return
		}

		if len(calls) != 1 || !slices.Equal(calls[0], []string{"claude", "-p", "--", request.Prompt}) ||
			result.Outcome != agentrun.Succeeded || result.WorkloadID != "id" ||
			result.LaunchID != request.LaunchID || result.Worker != request.Worker {
			t.Fatalf("run: %q, %+v", calls, result)
		}
	})
}

func TestAgentOneWordPrompt(t *testing.T) {
	t.Parallel()

	agent := workload.Agent{Run: func(
		_ context.Context, _ domain.LocalOptions, argv []string, _, _ io.Writer,
	) (string, int, error) {
		want := []string{"claude", "-p", "--", "doctor"}
		if !slices.Equal(argv, want) {
			t.Fatalf("command = %q, want %q", argv, want)
		}

		return "id", 0, nil
	}}
	if result := agent.Launch(t.Context(), launch("doctor")); result.Outcome != agentrun.Succeeded {
		t.Fatalf("launch = %+v", result)
	}
}

// Safety: however much output comes in whatever pieces, the result keeps a prefix
// of it, never changes a known exit status, and succeeds only when it's whole.
func TestAgentCapture(t *testing.T) {
	t.Parallel()

	const outLimit, errLimit = 256 << 10, 16 << 10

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

	rapid.Check(t, func(t *rapid.T) {
		end := rapid.SampledFrom(ends).Draw(t, "end")
		var outputs [2]strings.Builder

		chunks := rapid.SliceOfN(rapid.IntRange(0, 1), 0, 12).Draw(t, "channels")
		lengths := rapid.SliceOfN(rapid.SampledFrom([]int{0, 1, errLimit - 1, errLimit, errLimit + 1,
			outLimit - 1, outLimit, outLimit + 1}),
			len(chunks), len(chunks)).Draw(t, "lengths")

		ctx := context.Background()
		if end.deadline {
			var cancel context.CancelFunc

			ctx, cancel = context.WithDeadline(ctx, time.Unix(0, 0))
			defer cancel()
		}

		result := workload.Agent{Run: func(
			_ context.Context, _ domain.LocalOptions, _ []string, stdout, stderr io.Writer,
		) (string, int, error) {
			for i, channel := range chunks {
				chunk := strings.Repeat("abcdefghijkl"[i:i+1], lengths[i])
				written, err := io.WriteString([2]io.Writer{stdout, stderr}[channel], chunk)
				if err != nil || written != lengths[i] {
					t.Fatalf("the output wasn't drained: %d, %v", written, err)
				}

				outputs[channel].WriteString(chunk)
			}

			return "id", end.code, end.err
		}}.Launch(ctx, launch("go"))

		outcome, reason := end.outcome, end.reason
		out, stderr := outputs[0].String(), outputs[1].String()
		if (len(out) > outLimit || len(stderr) > errLimit) && end.code >= 0 {
			outcome, reason = agentrun.Failed, "output-too-large"
		}

		if end.code < 0 {
			if result.ExitCode != nil {
				t.Fatalf("unknown exit status recorded as %d", *result.ExitCode)
			}
		} else if result.ExitCode == nil || *result.ExitCode != end.code {
			t.Fatalf("exit status = %v, want %d", result.ExitCode, end.code)
		}

		if result.Outcome != outcome || result.Reason != reason ||
			result.Stdout != out[:min(len(out), outLimit)] ||
			result.Stderr != stderr[:min(len(stderr), errLimit)] {
			t.Fatalf("%+v with %d and %d input bytes: outcome %s, reason %q, captured %d and %d bytes",
				end, len(out), len(stderr), result.Outcome, result.Reason, len(result.Stdout), len(result.Stderr))
		}
	})
}

// A run that gives nobody a status, after its context was canceled, is lost.
func TestAgentCancelled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())

	result := workload.Agent{Run: func(
		runCtx context.Context, _ domain.LocalOptions, _ []string, _, _ io.Writer,
	) (string, int, error) {
		cancel()

		if runCtx.Err() != context.Canceled {
			t.Fatalf("runner context = %v, want canceled", runCtx.Err())
		}

		return "id", -1, context.Canceled
	}}.Launch(ctx, launch("go"))

	if result.Outcome != agentrun.Lost || result.ExitCode != nil {
		t.Fatalf("%+v", result)
	}
}
