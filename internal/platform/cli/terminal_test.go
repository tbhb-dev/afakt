// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli_test

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/creack/pty"
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

const (
	columns   = 91
	claudeKey = "CLAUDECODE"
)

// terminal returns the person's and the program's sides of a new terminal.
func terminal(t *testing.T, width uint16) (*os.File, *os.File) {
	t.Helper()

	person, program, err := pty.Open()
	if errors.Is(err, pty.ErrUnsupported) {
		t.Skip("this system has no pseudo-terminal")
	}

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = program.Close()
		_ = person.Close()
	})

	err = pty.Setsize(person, &pty.Winsize{Rows: 30, Cols: width, X: 0, Y: 0})
	if err != nil {
		t.Fatal(err)
	}

	return person, program
}

func regularFile(t *testing.T) *os.File {
	t.Helper()

	file, err := os.Create(filepath.Join(t.TempDir(), "file"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = file.Close() })

	return file
}

// A command must not ask a question that nobody can see or answer, or one that an agent
// or CI would answer. Each refusal here differs in one thing from a case that may ask.
func TestInteractive(t *testing.T) {
	t.Parallel()

	_, screen := terminal(t, columns)
	file := regularFile(t)

	for _, test := range []struct {
		name      string
		stdin     io.Reader
		stderr    io.Writer
		variables map[string]string
		want      bool
	}{
		{"a person", screen, screen, nil, true},
		{"human output", screen, screen, map[string]string{outputKey: cli.ModeHuman}, true},
		{"JSON output", screen, screen, map[string]string{outputKey: cli.ModeJSON}, false},
		{"plain output", screen, screen, map[string]string{outputKey: cli.ModePlain}, false},
		{"CI", screen, screen, map[string]string{"CI": "true"}, false},
		{"an agent", screen, screen, map[string]string{"AI_AGENT": "1"}, false},
		{"Claude Code", screen, screen, map[string]string{claudeKey: "1"}, false},
		{"Codex", screen, screen, map[string]string{"CODEX_THREAD_ID": "1"}, false},
		{"input from a file", file, screen, nil, false},
		{"input from a reader", strings.NewReader("y\n"), screen, nil, false},
		{"no input", nil, screen, nil, false},
		{"errors to a file", screen, file, nil, false},
		{"errors to a writer", screen, io.Discard, nil, false},
	} {
		got := cli.RegisterOutputFlags(new(cobra.Command), prefix).
			Interactive(test.stdin, test.stderr, environment(test.variables).Getenv)
		if got != test.want {
			t.Errorf("%s: Interactive = %t", test.name, got)
		}
	}
}

func TestReadOutput(t *testing.T) {
	t.Parallel()

	_, screen := terminal(t, columns)
	agent := map[string]string{claudeKey: "1"}

	for _, test := range []struct {
		name      string
		out       io.Writer
		variables map[string]string
		format    string
		agent     bool
		width     int
	}{
		{"a terminal", screen, nil, cli.ModeHuman, false, columns},
		{"an agent", screen, agent, cli.ModeJSON, true, columns},
		{"a file", regularFile(t), nil, cli.ModePlain, false, 0},
		{"a writer", io.Discard, nil, cli.ModePlain, false, 0},
	} {
		root := new(cobra.Command)

		got, err := environment(
			test.variables,
		).ReadOutput(cli.RegisterOutputFlags(root, prefix), test.out)
		if err != nil || got.Format != test.format || got.Agent != test.agent ||
			got.Width != test.width {
			t.Errorf("%s: got %+v, %v", test.name, got, err)
		}
	}
}

func TestReadOutputInvalid(t *testing.T) {
	t.Parallel()

	p := environment(map[string]string{outputKey: "yaml"})

	_, err := p.ReadOutput(cli.RegisterOutputFlags(new(cobra.Command), prefix), io.Discard)
	if _, ok := errors.AsType[*cli.FlagError](err); !ok {
		t.Errorf("got %v, want a usage error", err)
	}
}

func TestExitKeepsDiagnosticOnOneLine(t *testing.T) {
	t.Parallel()

	const (
		width   = 60
		code    = "sign-out-cleanup-failed"
		message = "Certificates and open streams can continue until they expire or you run the server command."
		want    = "error: " + code + ": " + message + "\n"
	)

	for _, mode := range []cli.OutputMode{
		{Format: cli.ModeHuman, Agent: false},
		{Format: cli.ModePlain, Agent: false},
		{Format: cli.ModePlain, Agent: true},
	} {
		person, screen := terminal(t, width)
		if got := cli.TerminalWidth(screen); got != width {
			t.Fatalf("terminal width = %d, want %d", got, width)
		}

		status := cli.Exit(cli.NewCodeError(code, message), screen, mode)

		line, err := bufio.NewReader(person).ReadString('\n')
		if err != nil || status != 1 || strings.ReplaceAll(line, "\r\n", "\n") != want {
			t.Errorf("Exit in %+v returned %d and wrote %q, read error %v, want status 1 and %q",
				mode, status, line, err, want)
		}
	}
}

func TestFieldWrapsAndEscapes(t *testing.T) {
	t.Parallel()

	const width = 60

	first := strings.Repeat("x", 58)
	got := cli.Field(width, "Server", first+"\x1b[2J")
	want := "Server:\n  " + first + "\n  " + `\x1b[2J` + "\n"

	if got != want {
		t.Errorf("wrapped field = %q, want %q", got, want)
	}
}
