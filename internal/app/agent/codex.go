// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"bytes"
	"encoding/json"
)

// maxLine is the longest line of events that is read. Codex has no limit of its own,
// and one line has the whole output of a command.
const maxLine = 2 << 20 // Bytes.

// codex is a run of Codex, whose standard output is its events.
func codex(model, effort, commands string) harness {
	events := &codexEvents{line: nil, skip: false, answer: "", complete: false, failure: ""}
	stderr := make(output, 0, maxStderr)

	return harness{
		argv: codexCommand(model, effort, commands), stdout: events, stderr: &stderr,
		read: func() report {
			// A failed turn's message comes first, or nobody would see why it failed.
			said := events.failure + string(stderr)

			return report{
				stdout:     events.answer[:min(len(events.answer), maxStdout)],
				stderr:     said[:min(len(said), maxStderr)],
				truncated:  len(events.answer) > maxStdout,
				unfinished: !events.complete,
			}
		},
	}
}

// codexCommand runs Codex once, with the prompt from its standard input. It runs
// commands without asking and without a sandbox of its own, because the workload is its
// sandbox. It reads the image's settings, and none from the user's home folder.
func codexCommand(model, effort, commands string) []string {
	argv := chosen([]string{
		"codex", "exec", "--json", "--skip-git-repo-check", "--ignore-user-config",
		"--dangerously-bypass-approvals-and-sandbox",
	}, "-m", model, effort)

	if commands != "" {
		argv = append([]string{"env", commands}, argv...)
		argv = append(argv,
			"-c", `hooks.PreToolUse=[{matcher="Bash",hooks=[{type="command",`+
				`command="/usr/local/bin/af agent check-command || exit 2",timeout=10,onFailure="block"}]}]`,
			"-c", `projects={"/workspace"={trust_level="untrusted"}}`,
			"--dangerously-bypass-hook-trust")
	}

	return append(argv, "-") // The prompt comes from the standard input.
}

// codexEvents reads what `codex exec --json` writes, one event on each line. It holds at
// most one line, and never fails a write.
type codexEvents struct {
	line     []byte // The start of a line that hasn't ended.
	skip     bool   // That line is over maxLine, so its rest goes too.
	answer   string // The last answer of the last turn.
	complete bool   // The last turn is complete.
	failure  string // Why the last turn failed, as a line, or empty.
}

func (e *codexEvents) Write(data []byte) (int, error) {
	written := len(data)

	for {
		part, rest, ended := bytes.Cut(data, []byte{'\n'})

		e.skip = e.skip || len(e.line)+len(part) > maxLine
		if !e.skip {
			e.line = append(e.line, part...)
		}

		if !ended {
			return written, nil
		}

		if !e.skip {
			e.read(e.line)
		}

		e.line, e.skip, data = e.line[:0], false, rest
	}
}

func (e *codexEvents) read(line []byte) {
	var event struct {
		Type string `json:"type"`
		Item struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"item"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}

	if json.Unmarshal(line, &event) != nil {
		return
	}

	switch event.Type {
	case "turn.started":
		e.answer, e.complete, e.failure = "", false, ""
	case "item.completed":
		if event.Item.Type == "agent_message" {
			e.answer = event.Item.Text
		}
	case "turn.completed":
		e.complete, e.failure = true, ""
	case "turn.failed":
		e.complete, e.failure = false, event.Error.Message+"\n"
	}
}
