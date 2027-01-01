// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package confirm_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/confirm"
	"go.tbhb.dev/afakt/internal/platform/cliprompt"
)

const waitLimit = 15 * time.Second

var errNoTTY = errors.New("no terminal")

func TestAskNonInteractive(t *testing.T) {
	t.Parallel()

	opened := false
	failOpen := func() (*os.File, *os.File, error) {
		opened = true

		return nil, nil, errNoTTY
	}
	human := cli.OutputMode{Format: cli.ModeHuman, Agent: false}

	for name, test := range map[string]struct {
		mode cli.OutputMode
		ci   string
	}{
		"agent":     {cli.OutputMode{Format: cli.ModeHuman, Agent: true}, ""},
		"plain":     {cli.OutputMode{Format: cli.ModePlain, Agent: false}, ""},
		"json":      {cli.OutputMode{Format: cli.ModeJSON, Agent: false}, ""},
		"CI":        {human, "true"},
		"no format": {cli.OutputMode{Format: "", Agent: false}, ""},
	} {
		getenv := func(string) string { return test.ci }

		yes, err := confirm.Ask(t.Context(), getenv, failOpen, test.mode, "info\n", "Proceed?")
		if yes || !errors.Is(err, cliprompt.ErrInteractiveRequired) || opened {
			t.Errorf("%s: got (%t, %v, opened=%t)", name, yes, err, opened)
		}
	}

	yes, err := confirm.Ask(
		t.Context(), func(string) string { return "" }, failOpen, human, "info\n", "Proceed?",
	)
	if yes || !errors.Is(err, cliprompt.ErrInteractiveRequired) || !errors.Is(err, errNoTTY) {
		t.Errorf("open error: got (%t, %v)", yes, err)
	}
}

func waitForPrompt(t *testing.T, keyboard *os.File, want string) {
	t.Helper()

	var seen strings.Builder

	buf := make([]byte, 256)
	for !strings.Contains(seen.String(), want) {
		count, err := keyboard.Read(buf)
		seen.Write(buf[:count])

		if err != nil {
			t.Fatalf("%q never showed (%v); screen=%q", want, err, seen.String())
		}
	}
}

func runAskAtTerminal(t *testing.T, keys string) (bool, error) {
	t.Helper()

	keyboard, terminal, err := pty.Open()
	if errors.Is(err, pty.ErrUnsupported) {
		t.Skip("this system has no pseudo-terminal")
	}

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _, _ = terminal.Close(), keyboard.Close() })

	ctx, stop := context.WithTimeout(t.Context(), waitLimit)
	defer stop()

	stopAfter := context.AfterFunc(ctx, func() { _ = terminal.Close() })
	defer stopAfter()

	type result struct {
		yes bool
		err error
	}

	gotCh := make(chan result, 1)
	open := func() (*os.File, *os.File, error) {
		file, openErr := os.OpenFile(terminal.Name(), os.O_RDWR, 0)

		return file, file, openErr
	}

	go func() {
		human := cli.OutputMode{Format: cli.ModeHuman, Agent: false}
		yes, askErr := confirm.Ask(
			ctx, func(string) string { return "" }, open, human, "Details.\n", "Continue?",
		)

		gotCh <- result{yes: yes, err: askErr}
	}()

	waitForPrompt(t, keyboard, "Continue? [y/N] ")

	_, err = keyboard.WriteString(keys)
	if err != nil {
		t.Fatal(err)
	}

	got := <-gotCh

	return got.yes, got.err
}

func TestAskAtTerminal(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		keys   string
		want   bool
		cancel bool
	}{
		"yes":    {"y", true, false},
		"no":     {"n", false, false},
		"Ctrl+C": {"\x03", false, true},
		"Ctrl+D": {"\x04", false, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			yes, err := runAskAtTerminal(t, test.keys)
			if yes != test.want || cli.Interrupted(err) != test.cancel ||
				(!test.cancel && err != nil) {
				t.Errorf("got (%t, %v)", yes, err)
			}
		})
	}
}
