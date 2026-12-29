// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strings"
)

// agy is a run of Antigravity, whose standard output is its events.
func agy(model, effort, prompt string) harness {
	events := &agyEvents{answer: "", complete: false, failure: ""}
	stderr := make(output, 0, maxStderr)

	return harness{
		// It runs commands without asking and without a sandbox of its own, because the
		// workload is its sandbox.
		argv: chosen([]string{
			"agy", "--dangerously-skip-permissions", "--sandbox=false",
			"--input-format", "stream-json", "--output-format", "stream-json",
		}, "--model", model, effort),
		stdin:  agyInput(prompt),
		stdout: &lines{read: events.read, line: nil, skip: false}, stderr: &stderr,
		read: func() report {
			return eventReport(events.answer, events.failure, stderr, events.complete)
		},
	}
}

// agyInput is the one line that gives agy its prompt. It escapes no more than JSON has
// to, so that the line isn't much longer than the prompt.
func agyInput(prompt string) *bytes.Reader {
	var event struct {
		Event   string `json:"event"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}

	event.Event, event.Message.Content = "user", prompt

	line, err := json.Marshal(event, jsontext.AllowInvalidUTF8(true))
	if err != nil {
		line = nil // Two strings always encode, and agy fails a run without input.
	}

	return bytes.NewReader(append(line, '\n'))
}

// agyEvents reads the events of agy, one on each line. Only a result matters.
type agyEvents struct {
	answer   string // The response of the last result.
	complete bool   // That result is a success with a response.
	failure  string // Its error, as a line, or empty.
}

func (e *agyEvents) read(line []byte) {
	var event struct {
		Event  string `json:"event"`
		Result struct {
			Status   string `json:"status"`
			Response string `json:"response"`
			Error    string `json:"error"`
		} `json:"result"`
	}

	// A model's text that isn't UTF-8 still counts.
	err := json.Unmarshal(line, &event, jsontext.AllowInvalidUTF8(true))
	if err != nil || event.Event != "result" {
		return
	}

	e.answer = event.Result.Response
	e.complete = event.Result.Status == "SUCCESS" && strings.TrimSpace(e.answer) != ""

	e.failure = ""
	if event.Result.Error != "" {
		e.failure = event.Result.Error + "\n"
	}
}
