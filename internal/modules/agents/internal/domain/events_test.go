// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/agents"
)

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

// Safety: a Codex or agy run succeeds only after exit status 0 and a complete last turn,
// and its stdout has only the last answer of that turn, however the events arrive.
func TestEventRuns(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		var events, answer, failure string

		var complete bool

		harness := rapid.SampledFrom([]string{agents.Codex, agents.Agy}).Draw(trial, "harness")
		if harness == agents.Codex {
			drawn, turn := drawEvents(trial)
			events, answer, failure, complete = drawn, turn.answer, turn.failure, turn.complete
		} else {
			drawn, last := drawAgyEvents(trial)
			events, answer, failure, complete = drawn, last.response, last.failure, last.complete
		}

		cuts := rapid.SliceOfN(rapid.IntRange(0, len(events)), 0, 20).Draw(trial, "cuts")
		stderr := strings.Repeat("e",
			rapid.SampledFrom([]int{0, 5, errLimit + 1}).Draw(trial, "stderr"))
		got := readOutput(trial, harness, events, stderr, cuts)

		said := failure + stderr
		if got.Stdout != answer[:min(len(answer), outLimit)] ||
			got.Stderr != said[:min(len(said), errLimit)] ||
			got.Truncated != (len(answer) > outLimit) || got.Unfinished == complete {
			trial.Fatalf("%d bytes %.20q, and %d bytes %.20q, truncated %t, unfinished %t",
				len(got.Stdout), got.Stdout, len(got.Stderr), got.Stderr,
				got.Truncated, got.Unfinished)
		}
	})
}
