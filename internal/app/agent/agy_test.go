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

func agyLaunch(prompt string) domain.Launch {
	request := launch(prompt)
	request.Harness, request.LLMProfile = domain.Agy, agyProfile

	return request
}

// agyCommand is the command of agy for a launch without a model or an effort.
func agyCommand() []string {
	return []string{
		"agy", "--dangerously-skip-permissions", "--sandbox=false",
		"--input-format", "stream-json", "--output-format", "stream-json",
	}
}

// agy gets this command, and this one line on its input.
func TestRunnerAgyCommand(t *testing.T) {
	t.Parallel()

	line := `{"event":"user","message":{"content":"say \"<hi>\"\nto Zoé"}}` + "\n"

	for _, test := range []struct{ model, effort, options string }{
		{"", "", ""},
		{"gemini-4-neon", "", "--model gemini-4-neon"},
		{"", "high", "--effort high"},
		{"gemini-4-neon", "low", "--model gemini-4-neon --effort low"},
	} {
		request := agyLaunch("say \"<hi>\"\nto Zoé")
		request.Model, request.Effort = test.model, test.effort

		var (
			argv  []string
			input []byte
		)

		agent.Runner{Slot: openSlot{}, View: gone, Run: func(
			_ context.Context, _ workload.LocalOptions, _ *workload.BundleInfo, _ io.ReadSeeker,
			command []string, stdin io.Reader, _, _ io.Writer,
		) (string, int, error) {
			argv = command
			input, _ = io.ReadAll(stdin) // It reads from memory.

			return "id", 0, nil
		}}.Launch(t.Context(), request)

		want := append(agyCommand(), strings.Fields(test.options)...)
		if !slices.Equal(argv, want) {
			t.Errorf("command %q, want %q", argv, want)
		}

		if string(input) != line {
			t.Errorf("input %q, want %q", input, line)
		}
	}
}

// Two lines of agy 1.6.5, one of a turn that succeeded and one of an unknown model.
const (
	agySuccess = `{"event":"result","result":{"conversation_id":"0d7dfcc3-4f54-468b-b99a-a2e8cf05da43",` +
		`"status":"SUCCESS","response":"ready 391\n","duration_seconds":5.053100658,"num_turns":1,` +
		`"usage":{"input_tokens":14003,"output_tokens":268,"thinking_tokens":206,` +
		`"cache_read_tokens":9314,"total_tokens":14271}}}` + "\n"
	agyReason = `invalid model selection (--model "no-such-model" --effort ""): model no-such-model ` +
		`is not recognized as a known model or custom model in settings`
	agyError = `{"event":"result","result":{"conversation_id":"","status":"ERROR","response":"",` +
		`"error":"invalid model selection (--model \"no-such-model\" --effort \"\"): model ` +
		`no-such-model is not recognized as a known model or custom model in settings"}}` + "\n"
)

func TestRunnerAgyLines(t *testing.T) {
	t.Parallel()

	const warning = "warning" // agy's own standard error.

	for _, test := range []struct {
		events         string
		code           int
		reason         string
		stdout, stderr string
	}{
		{agySuccess, 0, "", "ready 391\n", warning},
		{agySuccess, 1, harnessFailed, "ready 391\n", warning},
		{agyError, 1, harnessFailed, "", agyReason + "\n" + warning},
		{agyError, 0, harnessFailed, "", agyReason + "\n" + warning},
		{`{"event":"step_update","status":"DONE"}` + "\n", 0, harnessFailed, "", warning},
	} {
		result, _ := runEvents(agyLaunch("go"), test.events, warning, nil, test.code)

		got := [3]string{result.Reason, result.Stdout, result.Stderr}
		if got != [3]string{test.reason, test.stdout, test.stderr} ||
			(result.Outcome == domain.Succeeded) != (test.reason == "") {
			t.Errorf("%.60s with %d: %+v", test.events, test.code, result)
		}
	}
}

// agyResult is what the last result of some events says.
type agyResult struct {
	response, failure string
	complete          bool
}

// drawAgyEvents draws events in any order, and says what their last result holds.
func drawAgyEvents(trial *rapid.T) (string, agyResult) {
	var (
		events strings.Builder
		last   agyResult
	)

	kinds := rapid.SliceOfN(rapid.SampledFrom([]string{
		"success", "error", "blank", otherEvent, longLine,
	}), 0, 8).Draw(trial, "events")

	for index, kind := range kinds {
		var line string

		switch kind {
		case "success":
			size := rapid.SampledFrom([]int{4, outLimit, outLimit + 1}).Draw(trial, "response")
			response := (strconv.Itoa(index) + strings.Repeat("a", size))[:size]
			line = `{"event":"result","result":{"status":"SUCCESS","response":"` + response + `"}}`
			last = agyResult{response: response, failure: "", complete: true}
		case "error":
			statuses := []string{"ERROR", "CANCELLED", "Success", ""}
			status := rapid.SampledFrom(statuses).Draw(trial, "status")
			message := "m" + strconv.Itoa(index)
			line = `{"event":"result","result":{"status":"` + status +
				`","response":"part","error":"` + message + `"}}`
			last = agyResult{response: "part", failure: message + "\n", complete: false}
		case "blank":
			line = `{"event":"result","result":{"status":"SUCCESS","response":" \n"}}`
			last = agyResult{response: " \n", failure: "", complete: false}
		case otherEvent:
			line = rapid.SampledFrom([]string{
				`{"event":"step_update","result":{"status":"SUCCESS","response":"no"}}`,
				`{"event":"init"}`,
				`{"event":"result"`,
				"",
			}).Draw(trial, "other")
		case longLine: // Over the limit of a line, so nothing reads it.
			line = `{"event":"result","result":{"status":"SUCCESS","response":"` +
				strings.Repeat("x", 2<<20) + `"}}`
		}

		events.WriteString(line + "\n")
	}

	return events.String(), last
}

// Safety: an agy launch succeeds only after exit status 0 and a last result that is a
// success with a response, and its stdout has only that response, however the events arrive.
func TestRunnerAgyEvents(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		events, last := drawAgyEvents(trial)
		cuts := rapid.SliceOfN(rapid.IntRange(0, len(events)), 0, 20).Draw(trial, "cuts")
		stderr := strings.Repeat("e",
			rapid.SampledFrom([]int{0, 5, errLimit + 1}).Draw(trial, "stderr"))
		code := rapid.SampledFrom([]int{0, 1}).Draw(trial, "code")
		result, _ := runEvents(agyLaunch("go"), events, stderr, cuts, code)

		outcome, reason := domain.Succeeded, ""

		switch {
		case len(last.response) > outLimit:
			outcome, reason = domain.Failed, outputTooLarge
		case code != 0 || !last.complete:
			outcome, reason = domain.Failed, harnessFailed
		}

		if result.Outcome != outcome || result.Reason != reason {
			trial.Fatalf("%s %q, want %s %q", result.Outcome, result.Reason, outcome, reason)
		}

		said := last.failure + stderr
		if result.Stdout != last.response[:min(len(last.response), outLimit)] ||
			result.Stderr != said[:min(len(said), errLimit)] {
			trial.Fatalf("wrong output: %d bytes %.20q, and %d bytes %.20q",
				len(result.Stdout), result.Stdout, len(result.Stderr), result.Stderr)
		}
	})
}
