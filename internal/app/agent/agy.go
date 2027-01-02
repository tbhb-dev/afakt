// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
)

// agyCommand runs Antigravity once, with the prompt from its standard input, as
// [agyInput] has it. It runs commands without asking and without a sandbox of its own,
// because the workload is its sandbox.
func agyCommand(model, effort string) []string {
	return chosen([]string{
		"agy", "--dangerously-skip-permissions", "--sandbox=false",
		"--input-format", "stream-json", "--output-format", "stream-json",
	}, "--model", model, effort)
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
