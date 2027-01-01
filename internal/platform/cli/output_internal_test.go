// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMarked(t *testing.T) {
	t.Parallel()

	for key, want := range map[string]bool{
		"AI_AGENT": true, "CLAUDECODE": true, "CODEX_THREAD_ID": true,
		"CLAUDE_CODE_SESSION_ID": false, "TERM": false,
	} {
		got := marked(func(name string) string {
			return map[string]string{key: "1"}[name]
		})
		if got != want {
			t.Errorf("with %s, marked = %t, want %t", key, got, want)
		}
	}
}

func TestDiagnosticTextWrapsAtTerminalWidth(t *testing.T) {
	t.Parallel()

	const (
		width   = 60
		code    = "sign-out-cleanup-failed"
		label   = "error: " + code + ":"
		message = "Certificates and open streams can continue until they expire or you run the server command."
	)

	wrapped := strings.Split(strings.TrimSuffix(diagnosticText(width, code, message), "\n"), "\n")
	if len(wrapped) != 3 || wrapped[0] != label {
		t.Fatalf("wrapped diagnostic = %q", wrapped)
	}

	for i, line := range wrapped[1:] {
		if len(line) > width {
			t.Errorf("line exceeds %d columns: %q", width, line)
		}

		wrapped[i+1] = strings.TrimPrefix(line, "  ")
	}

	if got := strings.Join(wrapped[1:], " "); got != message {
		t.Errorf("wrapped message = %q", got)
	}

	if got := diagnosticText(0, code, message); got != label+" "+message+"\n" {
		t.Errorf("diagnostic on a pipe = %q", got)
	}
}

func TestDiagnosticTextKeepsUnicodeInLongWords(t *testing.T) {
	t.Parallel()

	const width = 60

	message := strings.Repeat("a", 57) + "é" + strings.Repeat("b", 70)
	formatted := strings.TrimSuffix(diagnosticText(width, codeFailure, message), "\n")
	wrapped := strings.Split(formatted, "\n")

	var out strings.Builder

	for _, line := range wrapped[1:] {
		if len(line) > width || !utf8.ValidString(line) {
			t.Errorf("invalid terminal line %q", line)
		}

		out.WriteString(strings.TrimPrefix(line, "  "))
	}

	if got := out.String(); got != message {
		t.Errorf("wrapped word = %q", got)
	}
}
