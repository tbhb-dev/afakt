// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"context"
	"errors"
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

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(data []byte) (int, error) { return f(data) }

// limit does what files.Limit does, which app code may not import.
func limit(to io.Writer, left int) io.Writer {
	return writerFunc(func(data []byte) (int, error) {
		kept := min(len(data), left)
		left -= kept
		_, err := to.Write(data[:kept])

		return len(data), errors.Join(err)
	})
}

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

		agent := workload.Agent{Limit: limit, Run: func(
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

		if len(calls) != 1 || !slices.Equal(calls[0], []string{"claude", "-p", request.Prompt}) ||
			result.Outcome != agentrun.Succeeded || result.WorkloadID != "id" {
			t.Fatalf("run: %q, %+v", calls, result)
		}
	})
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
		sizes := [2]int{}
		chunks := rapid.SliceOfN(rapid.IntRange(0, 1), 0, 12).Draw(t, "channels")
		lengths := rapid.SliceOfN(rapid.SampledFrom([]int{1, errLimit, outLimit - 1, outLimit}),
			len(chunks), len(chunks)).Draw(t, "lengths")

		ctx := context.Background()
		if end.deadline {
			var cancel context.CancelFunc

			ctx, cancel = context.WithDeadline(ctx, time.Unix(0, 0))
			defer cancel()
		}

		result := workload.Agent{Limit: limit, Run: func(
			_ context.Context, _ domain.LocalOptions, _ []string, stdout, stderr io.Writer,
		) (string, int, error) {
			for i, channel := range chunks {
				written, err := []io.Writer{stdout, stderr}[channel].
					Write([]byte(strings.Repeat("x", lengths[i])))
				if err != nil || written != lengths[i] {
					t.Fatalf("the output wasn't drained: %d, %v", written, err)
				}

				sizes[channel] += lengths[i]
			}

			return "id", end.code, end.err
		}}.Launch(ctx, launch("go"))

		outcome, reason := end.outcome, end.reason
		if (sizes[0] > outLimit || sizes[1] > errLimit) && end.code >= 0 {
			outcome, reason = agentrun.Failed, "output-too-large"
		}

		known := result.ExitCode != nil && *result.ExitCode == end.code
		if result.Outcome != outcome || result.Reason != reason || known != (end.code >= 0) ||
			len(result.Stdout) != min(sizes[0], outLimit) ||
			len(result.Stderr) != min(sizes[1], errLimit) {
			t.Fatalf("%+v of %v bytes: %s %q, %d and %d bytes",
				end, sizes, result.Outcome, result.Reason, len(result.Stdout), len(result.Stderr))
		}
	})
}

// A run that gives nobody a status, after its context was canceled, is lost.
func TestAgentCancelled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())

	result := workload.Agent{Limit: limit, Run: func(
		context.Context, domain.LocalOptions, []string, io.Writer, io.Writer,
	) (string, int, error) {
		cancel()

		return "id", -1, errors.Join(ctx.Err())
	}}.Launch(ctx, launch("go"))

	if result.Outcome != agentrun.Lost || result.ExitCode != nil {
		t.Fatalf("%+v", result)
	}
}
