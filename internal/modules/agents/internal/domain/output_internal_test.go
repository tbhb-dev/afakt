// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/agents"
)

// drawLength draws a length below, at, or past a limit of the reader.
func drawLength(trial *rapid.T, label string, limit int) int {
	return rapid.SampledFrom([]int{0, 1, limit - 1, limit, limit + 1, 3 * limit}).Draw(trial, label)
}

// held checks what the reader keeps between two writes.
func held(trial *rapid.T, reader *OutputReader) {
	switch stdout := reader.stdout.(type) {
	case *lines:
		if len(stdout.line) > maxLine {
			trial.Fatalf("it keeps a line of %d bytes", len(stdout.line))
		}
	case *output:
		if len(*stdout) > maxStdout+1 {
			trial.Fatalf("it keeps an answer of %d bytes", len(*stdout))
		}
	default:
		trial.Fatalf("an unknown writer: %T", stdout)
	}

	stderr, ok := reader.stderr.(*output)
	if !ok || len(*stderr) > maxStderr {
		trial.Fatalf("it keeps diagnostics over the limit")
	}
}

// Safety: however long a line, an answer, or the diagnostics are, the reader never keeps
// more than their limits.
func TestReaderBounds(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		harness := rapid.SampledFrom([]string{agents.Claude, agents.Codex, agents.Agy}).
			Draw(trial, "harness")
		size := drawLength(trial, "answer", maxStdout)
		answer := strings.Repeat("a", size)
		reader := NewOutputReader(harness)

		// A line that ends only after the answer, at a drawn length of its own.
		stdout := []string{strings.Repeat("x", drawLength(trial, "line", maxLine)), "\n"}

		switch harness {
		case agents.Codex:
			stdout = append(
				stdout,
				`{"type":"item.completed","item":{"type":"agent_message","text":"`,
				answer,
				`"}}`+"\n",
				`{"type":"turn.completed"}`+"\n",
			)
		case agents.Agy:
			stdout = append(stdout, `{"event":"result","result":{"status":"SUCCESS","response":"`,
				answer, `"}}`+"\n")
		default:
			stdout = []string{answer}
		}

		diagnostics := strings.Repeat("e", drawLength(trial, "stderr", maxStderr))

		for _, piece := range stdout {
			_, _ = reader.Stdout().Write([]byte(piece))
			held(trial, reader)
			_, _ = reader.Stderr().Write([]byte(diagnostics))
			held(trial, reader)
		}

		got := reader.Report()
		if len(got.Stdout) != min(size, maxStdout) || got.Truncated != (size > maxStdout) ||
			len(got.Stderr) > maxStderr {
			trial.Fatalf("%d bytes of %d, truncated %t, %d bytes of diagnostics",
				len(got.Stdout), size, got.Truncated, len(got.Stderr))
		}
	})
}
