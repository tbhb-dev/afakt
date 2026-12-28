// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"reflect"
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

// Safety: a valid launch starts one main process, with its prompt as one argument and
// nothing else from the launch in the command.
func TestAgentArguments(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		request := launch(rapid.StringOf(rapid.SampledFrom([]rune("a -\n\t'\"$;|&`\\é\x00"))).
			Filter(func(prompt string) bool { return launch(prompt).Validate() == nil }).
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
		tooLarge bool // More output than the result keeps, whatever else comes.
		outcome  agentrun.Outcome
		reason   string
	}{
		{0, nil, false, false, agentrun.Succeeded, ""},
		{7, nil, false, false, agentrun.Failed, "harness-failed"},
		{0, domain.ErrFilesLeft, false, false, agentrun.Failed, "workload-not-removed"},
		{0, domain.ErrFilesLeft, false, true, agentrun.Failed, "output-too-large"},
		{0, nil, true, false, agentrun.Succeeded, ""}, // The status arrived in time.
		{-1, domain.ErrNotStarted, false, false, agentrun.Failed, "workload-not-started"},
		{-1, io.ErrUnexpectedEOF, false, false, agentrun.Lost, "exit-unknown"},
		{-1, context.Canceled, false, false, agentrun.Lost, "exit-unknown"},
		{-1, context.DeadlineExceeded, true, false, agentrun.TimedOut, "time-limit"},
		{-1, domain.ErrNotStarted, true, false, agentrun.TimedOut, "time-limit"},
	}

	rapid.Check(t, func(trial *rapid.T) {
		end := rapid.SampledFrom(ends).Draw(trial, "end")
		ctx := parent

		if end.deadline {
			ctx = expired
		}

		var outputs [2][]byte

		var log strings.Builder

		agent := workload.Agent{Log: slog.New(slog.NewJSONHandler(&log, nil)), Run: func(
			_ context.Context, _ domain.LocalOptions, _ []string, stdout, stderr io.Writer,
		) (string, int, error) {
			outputs = writeAgentChunks(trial, [2]io.Writer{stdout, stderr})

			if end.tooLarge {
				_, _ = stderr.Write(make([]byte, errLimit+1))
				outputs[1] = append(outputs[1], make([]byte, errLimit+1)...)
			}

			return "id", end.code, end.err
		}}
		result := agent.Launch(ctx, launch("go"))
		// The error goes to the log. The words below have none of it.
		checkAgentLog(trial, log.String(), end.err, result.Reason)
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

// checkAgentLog requires one entry with the launch and its error, and none without
// an error. A workload that didn't start keeps its own entry.
func checkAgentLog(trial *rapid.T, log string, end error, reason string) {
	var want []map[string]any

	if end != nil {
		entry := map[string]any{
			"level": "WARN", "launch": launch("go").LaunchID, "reason": end.Error(),
			"msg": "agent workload didn't start",
		}
		if !errors.Is(end, domain.ErrNotStarted) {
			entry["msg"], entry["afakt.result.reason"] = "agent launch ended with an error", reason
			entry["workload"] = "id"
		}

		want = append(want, entry)
	}

	var got []map[string]any

	for line := range strings.Lines(log) {
		var entry map[string]any

		err := json.Unmarshal([]byte(line), &entry)
		if err != nil {
			trial.Fatalf("log line %q: %v", line, err)
		}

		delete(entry, "time")

		got = append(got, entry)
	}

	if !reflect.DeepEqual(got, want) {
		trial.Fatalf("log of %v: %v, want %v", end, got, want)
	}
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

// A run that gives nobody a status, after its context was canceled, is lost. The
// cancel itself isn't logged. A failed removal is, and so is an end that came first.
func TestAgentCancelled(t *testing.T) {
	t.Parallel()

	for _, end := range []struct {
		err    error
		logged bool
	}{
		{context.Canceled, false},
		{errors.Join(context.Canceled, domain.ErrNotRemoved), true},
		{errors.Join(domain.ErrNotStarted, context.Canceled), true},
		{io.ErrUnexpectedEOF, true},
	} {
		ctx, cancel := context.WithCancel(t.Context())

		var log strings.Builder

		result := workload.Agent{Log: slog.New(slog.NewTextHandler(&log, nil)), Run: func(
			runCtx context.Context, _ domain.LocalOptions, _ []string, _, _ io.Writer,
		) (string, int, error) {
			cancel()

			if !errors.Is(runCtx.Err(), context.Canceled) {
				t.Fatalf("runner context = %v, want canceled", runCtx.Err())
			}

			return "id", -1, end.err
		}}.Launch(ctx, launch("go"))

		if result.ExitCode != nil || (log.Len() > 0) != end.logged ||
			!errors.Is(end.err, domain.ErrNotStarted) && result.Outcome != agentrun.Lost {
			t.Errorf("%v: %+v, and the log has %q", end.err, result, log.String())
		}
	}
}
