// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"strings"

	legacy "encoding/json" // Codex's events keep its rules for text that isn't UTF-8.

	"go.tbhb.dev/afakt/internal/modules/agents"
)

const (
	maxStdout = 256 << 10 // Bytes.
	maxStderr = 16 << 10
)

// Report is what the output of a harness says.
type Report struct {
	Stdout, Stderr string // The result's, within its limits.
	Truncated      bool   // The answer was over its limit, which fails the launch.
	Unfinished     bool   // The harness didn't say that it finished its work.
}

// OutputReader reads what one run of a harness writes. Write each stream to its writer,
// and call Report after the last write. No write fails, and the reader keeps a bounded
// part of what it gets. It can't tell whether it got the whole of a stream.
type OutputReader struct {
	stdout, stderr io.Writer
	report         func() Report
}

// NewOutputReader returns a reader for the output of harness, which is [agents.Claude],
// [agents.Codex], or [agents.Agy]. Another one reads as Claude Code's.
func NewOutputReader(harness string) *OutputReader {
	switch harness {
	case agents.Codex:
		events := &codexEvents{answer: "", complete: false, failure: ""}

		return eventReader(events.read, func(stderr output) Report {
			return eventReport(events.answer, events.failure, stderr, events.complete)
		})
	case agents.Agy:
		events := &agyEvents{answer: "", complete: false, failure: ""}

		return eventReader(events.read, func(stderr output) Report {
			return eventReport(events.answer, events.failure, stderr, events.complete)
		})
	default:
		return answerReader()
	}
}

// Stdout takes the harness's standard output.
func (r *OutputReader) Stdout() io.Writer { return r.stdout }

// Stderr takes the harness's standard error.
func (r *OutputReader) Stderr() io.Writer { return r.stderr }

// Report says what the output so far says. A last line of events that has no newline
// isn't part of it.
func (r *OutputReader) Report() Report { return r.report() }

// answerReader reads Claude Code, whose standard output is its answer.
func answerReader() *OutputReader {
	// Keep one extra byte of the answer to detect overflow.
	stdout := make(output, 0, maxStdout+1)
	stderr := make(output, 0, maxStderr)

	return &OutputReader{
		stdout: &stdout, stderr: &stderr,
		report: func() Report {
			return Report{
				Stdout:     string(stdout[:min(len(stdout), maxStdout)]),
				Stderr:     string(stderr),
				Truncated:  len(stdout) > maxStdout,
				Unfinished: false, // Its exit status says it all.
			}
		},
	}
}

// eventReader reads a harness whose standard output is events, one on each line.
func eventReader(read func([]byte), report func(stderr output) Report) *OutputReader {
	stderr := make(output, 0, maxStderr)

	return &OutputReader{
		stdout: &lines{read: read, line: nil, skip: false}, stderr: &stderr,
		report: func() Report { return report(stderr) },
	}
}

// output fills a fixed-size buffer, then drains without calling another writer.
type output []byte

func (o *output) Write(data []byte) (int, error) {
	kept := min(len(data), cap(*o)-len(*o))
	*o = append(*o, data[:kept]...)

	return len(data), nil
}

// maxLine is the longest line of events that is read. Codex has no limit of its own,
// and one line has the whole output of a command. The longest answer that a result keeps
// fits, also when JSON makes 6 bytes of each of its bytes.
const maxLine = 2 << 20 // Bytes.

// lines gives each line of a harness's events to read, which mustn't keep it. It holds at
// most one line, skips a line over maxLine, and never fails a write.
type lines struct {
	read func([]byte)
	line []byte // The start of a line that hasn't ended.
	skip bool   // That line is over maxLine, so its rest goes too.
}

func (l *lines) Write(data []byte) (int, error) {
	written := len(data)

	for {
		part, rest, ended := bytes.Cut(data, []byte{'\n'})

		l.skip = l.skip || len(l.line)+len(part) > maxLine
		if !l.skip {
			l.line = append(l.line, part...)
		}

		if !ended {
			return written, nil
		}

		if !l.skip {
			l.read(l.line)
		}

		l.line, l.skip, data = l.line[:0], false, rest
	}
}

// eventReport is the report of a harness whose standard output is events. The reason of a
// failure comes first in standard error, or nobody would see why the run failed.
func eventReport(answer, failure string, stderr output, complete bool) Report {
	said := failure + string(stderr)

	return Report{
		Stdout:     answer[:min(len(answer), maxStdout)],
		Stderr:     said[:min(len(said), maxStderr)],
		Truncated:  len(answer) > maxStdout,
		Unfinished: !complete,
	}
}

// codexEvents reads what `codex exec --json` writes, one event on each line.
type codexEvents struct {
	answer   string // The last answer of the last turn.
	complete bool   // The last turn is complete.
	failure  string // Why the last turn failed, as a line, or empty.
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

	if legacy.Unmarshal(line, &event) != nil {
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
