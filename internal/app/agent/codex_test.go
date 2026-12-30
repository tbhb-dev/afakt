// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent_test

import (
	"context"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/agent"
	domain "go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// runCodex runs a Codex launch against a main process that writes these streams, stdout
// in pieces that end at the cuts, and ends with code.
func runCodex(stdout, stderr string, cuts []int, code int) (domain.Result, []string) {
	request := launch("go")
	request.Harness, request.LLMProfile = domain.Codex, codexProfile

	return runEvents(request, stdout, stderr, cuts, code)
}

// runEvents is runCodex for any launch. It also returns the command.
func runEvents(
	request domain.Launch, stdout, stderr string, cuts []int, code int,
) (domain.Result, []string) {
	var argv []string

	result := agent.Runner{Slot: openSlot{}, View: gone, Run: func(
		_ context.Context, _ workload.LocalOptions, _ *workload.BundleInfo, _ io.ReadSeeker, command []string,
		_ io.Reader, out, errOut io.Writer,
	) (string, int, error) {
		argv = command
		_, _ = io.WriteString(errOut, stderr) // The capture never fails.

		start := 0
		for _, end := range append(slices.Sorted(slices.Values(cuts)), len(stdout)) {
			_, _ = io.WriteString(out, stdout[start:end])
			start = end
		}

		return "id", code, nil
	}}.Launch(context.Background(), request)

	return result, argv
}

// One turn with a command gives its last answer, although Codex wrote more than
// 16 KiB of standard error.
func TestRunnerCodex(t *testing.T) {
	t.Parallel()

	const events = `{"type":"thread.started","thread_id":"t"}
{"type":"turn.started"}
{"type":"item.completed","item":{"id":"item_0","type":"agent_message","text":"I'll look first."}}
{"type":"item.completed","item":{"id":"item_1","type":"command_execution","command":"ls",` +
		`"aggregated_output":"a\n","exit_code":0,"status":"completed"}}
{"type":"item.completed","item":{"id":"item_2","type":"agent_message","text":"Done."}}
{"type":"turn.completed","usage":{"input_tokens":3,"output_tokens":3}}
`

	stderr := strings.Repeat("e", errLimit+1)
	result, argv := runCodex(events, stderr, nil, 0)

	want := []string{
		"codex", "exec", "--json", "--skip-git-repo-check", "--ignore-user-config",
		"--dangerously-bypass-approvals-and-sandbox", "-",
	}
	if !slices.Equal(argv, want) {
		t.Errorf("command %q, want %q", argv, want)
	}

	if result.Outcome != domain.Succeeded || result.Stdout != "Done." ||
		result.Stderr != stderr[:errLimit] {
		t.Errorf("%s %s: %q, %d bytes of stderr",
			result.Outcome, result.Reason, result.Stdout, len(result.Stderr))
	}
}

// The kinds of drawn events that both harnesses have: one that doesn't count, and one
// on a line over the limit.
const otherEvent, longLine = "other", "long"

// codexTurn is what the last turn of some events says.
type codexTurn struct {
	answer, failure string
	complete        bool
}

// drawEvents draws events in any order, and says what their last turn holds.
func drawEvents(trial *rapid.T) (string, codexTurn) {
	var (
		events strings.Builder
		turn   codexTurn
	)

	kinds := rapid.SliceOfN(rapid.SampledFrom([]string{
		"start", "answer", "complete", "fail", otherEvent, longLine,
	}), 0, 12).Draw(trial, "events")

	for index, kind := range kinds {
		var line string

		switch kind {
		case "start":
			line = `{"type":"turn.started"}`
			turn = codexTurn{answer: "", failure: "", complete: false}
		case "answer":
			size := rapid.SampledFrom([]int{4, outLimit, outLimit + 1}).Draw(trial, "answer")
			turn.answer = (strconv.Itoa(index) + strings.Repeat("a", size))[:size]
			line = `{"type":"item.completed","item":{"type":"agent_message","text":"` + turn.answer + `"}}`
		case "complete":
			line, turn.complete, turn.failure = `{"type":"turn.completed","usage":{}}`, true, ""
		case "fail":
			size := rapid.SampledFrom([]int{4, errLimit}).Draw(trial, "message")
			message := (strconv.Itoa(index) + strings.Repeat("m", size))[:size]
			line = `{"type":"turn.failed","error":{"message":"` + message + `"}}`
			turn.complete, turn.failure = false, message+"\n"
		case otherEvent:
			line = rapid.SampledFrom([]string{
				`{"type":"error","message":"retrying"}`,
				`{"type":"item.completed","item":{"type":"reasoning","text":"hm"}}`,
				`{"type":"item.started","item":{"type":"agent_message","text":"no"}}`,
				`{"type":"turn.completed"`,
				"",
			}).Draw(trial, "other")
		case longLine: // Over the limit of a line, so nothing reads it.
			line = `{"type":"item.completed","item":{"type":"agent_message","text":"` +
				strings.Repeat("x", 2<<20) + `"}}`
		}

		events.WriteString(line + "\n")
	}

	return events.String(), turn
}

// Safety: a Codex launch succeeds only after exit status 0 and a complete last turn, and
// its stdout has only the last answer of that turn, however the events arrive.
func TestRunnerCodexEvents(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		events, turn := drawEvents(trial)
		cuts := rapid.SliceOfN(rapid.IntRange(0, len(events)), 0, 20).Draw(trial, "cuts")
		stderr := strings.Repeat("e",
			rapid.SampledFrom([]int{0, 5, errLimit + 1}).Draw(trial, "stderr"))
		code := rapid.SampledFrom([]int{0, 1}).Draw(trial, "code")
		result, _ := runCodex(events, stderr, cuts, code)

		outcome, reason := domain.Succeeded, ""

		switch {
		case len(turn.answer) > outLimit:
			outcome, reason = domain.Failed, outputTooLarge
		case code != 0 || !turn.complete:
			outcome, reason = domain.Failed, harnessFailed
		}

		if result.Outcome != outcome || result.Reason != reason {
			trial.Fatalf("%s %q, want %s %q", result.Outcome, result.Reason, outcome, reason)
		}

		said := turn.failure + stderr
		if result.Stdout != turn.answer[:min(len(turn.answer), outLimit)] ||
			result.Stderr != said[:min(len(said), errLimit)] {
			trial.Fatalf("wrong output: %d bytes %.20q, and %d bytes %.20q",
				len(result.Stdout), result.Stdout, len(result.Stderr), result.Stderr)
		}
	})
}
