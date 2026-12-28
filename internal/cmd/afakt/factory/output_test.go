// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package factory_test

import (
	"errors"
	"io"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/creack/pty"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
)

// Only a person at a terminal that can show it gets a line that's overwritten.
func TestAnimates(t *testing.T) {
	t.Parallel()

	_, terminal, err := pty.Open()
	if errors.Is(err, pty.ErrUnsupported) {
		t.Skip(err)
	}

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = terminal.Close() })

	file, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = file.Close() })

	person := map[string]string{"TERM": "xterm-256color"}
	check := func(name string, stdin *os.File, stderr io.Writer, set string, want bool) {
		env := maps.Clone(person)
		key, value, _ := strings.Cut(set, "=")
		env[key] = value

		got := factory.Animates(stdin, stderr, func(key string) string { return env[key] })
		if got != want {
			t.Errorf("%s %s: animates %t", name, set, got)
		}
	}

	for _, set := range []string{"", "NO_COLOR=1", "AFAKT_OUTPUT=human"} {
		check("a person", terminal, terminal, set, true)
	}

	for _, set := range []string{
		"CI=true", "AI_AGENT=1", "CLAUDECODE=1", "CODEX_THREAD_ID=1", "ACCESSIBLE=1", "TERM=dumb",
		"TERM=", "REDUCED_MOTION=1", "PREFERS_REDUCED_MOTION=1", "AFAKT_OUTPUT=plain",
	} {
		check("a terminal", terminal, terminal, set, false)
	}

	check("input from a file", file, terminal, "", false)
	check("errors to a file", terminal, file, "", false)
	check("errors to a buffer", terminal, new(strings.Builder), "", false)
}
