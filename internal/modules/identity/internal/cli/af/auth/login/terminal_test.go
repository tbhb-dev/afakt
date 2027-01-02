// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package login_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/af/auth/login"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

func TestTerminalPaste(t *testing.T) {
	t.Parallel()

	person, screen := openTerminal(t)
	paste := longPaste(t)
	opts, request := promptLogin(screen)

	opts.Ask = func(_ context.Context, _ cli.OutputMode, text, question string) (bool, error) {
		checkAskPrompt(t, text, question)

		return false, nil
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	pipe := request
	pipe.Pipe = true

	termErr := login.Run(ctx, opts, pipe)
	wantCode(t, termErr, "terminal-stdin")

	if cli.Hint(termErr) != program+" auth login" {
		t.Errorf("terminal-stdin hint = %q", cli.Hint(termErr))
	}

	agentOpts := opts
	agentOpts.DetectAgent = func() bool { return true }
	wantCode(t, login.Run(ctx, agentOpts, request), interactiveRequired)

	waiting, saw := terminalOutput(person)
	done := typeAtPrompt(ctx, t, opts, request, person, waiting, "\x1b[200~"+paste+"\x1b[201~\r")
	confirmPaste(ctx, t, done)
	assertHidden(ctx, t, saw, paste)
}

func TestTerminalInterrupt(t *testing.T) {
	t.Parallel()

	person, screen := openTerminal(t)
	// Login closes its terminal. Keep a separate handle to inspect the same terminal.
	observer, err := os.OpenFile(filepath.Clean(screen.Name()), os.O_RDONLY|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = observer.Close() })

	before, err := term.GetState(int(observer.Fd()))
	if err != nil {
		t.Fatal(err)
	}

	opts, request := promptLogin(screen)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	waiting, _ := terminalOutput(person)
	done := typeAtPrompt(ctx, t, opts, request, person, waiting, "\x03")

	select {
	case err := <-done:
		if !errors.As(err, new(*cli.CancelError)) {
			t.Fatal("Ctrl+C did not return cli.CancelError")
		}
	case <-ctx.Done():
		t.Fatal("login did not return after Ctrl+C")
	}

	after, err := term.GetState(int(observer.Fd()))
	if err != nil || !reflect.DeepEqual(after, before) {
		t.Fatalf("terminal settings were not restored after Ctrl+C: %v", err)
	}
}

func TestTerminalTooLongPaste(t *testing.T) {
	t.Parallel()

	person, screen := openTerminal(t)
	opts, request := promptLogin(screen)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	waiting, _ := terminalOutput(person)
	oversized := "\x1b[200~" + strings.Repeat("a", (32<<10)+1) + "\x1b[201~\r"
	done := typeAtPrompt(ctx, t, opts, request, person, waiting, oversized)

	select {
	case err := <-done:
		wantCode(t, err, "sign-in-string-too-long")

		if cli.Hint(err) != "afakt-next auth token create" {
			t.Errorf("sign-in-string-too-long hint = %q", cli.Hint(err))
		}
	case <-ctx.Done():
		t.Fatal("login did not return after oversized paste")
	}
}

func promptLogin(screen *os.File) (login.Options, login.Request) {
	return login.Options{
		Output: nil, AFID: nil, Hostname: nil, SignIn: nil, Exchange: nil,
		Process: cli.Process{
			Args: nil, Stdout: io.Discard, Stderr: io.Discard, Version: "test",
			Stdin:     screen,
			LookupEnv: func(string) (string, bool) { return "", false },
		},
		Program:         program,
		Admin:           "afakt-next",
		OutsideWorkload: func() error { return nil }, DetectAgent: nil,
		Terminal: func() (*os.File, *os.File, error) { return screen, screen, nil },
		Ask:      nil,
	}, login.Request{
		Mode: cli.OutputMode{Format: cli.ModeHuman, Agent: false}, Out: io.Discard,
		Width: 0, Pipe: false, Yes: false, KeyInFile: false, File: "",
	}
}

func typeAtPrompt(
	ctx context.Context, t *testing.T, opts login.Options, request login.Request,
	person *os.File, waiting <-chan struct{}, keys string,
) <-chan error {
	t.Helper()

	done := make(chan error, 1)

	go func() { done <- login.Run(ctx, opts, request) }()

	select {
	case <-waiting:
	case err := <-done:
		t.Fatalf("login left the terminal before prompting: %v", err)
	case <-ctx.Done():
		t.Fatal("no prompt")
	}

	typed := make(chan error, 1)

	go func() { _, err := io.WriteString(person, keys); typed <- err }()

	select {
	case err := <-typed:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("could not type at the prompt")
	}

	return done
}

func terminalOutput(person *os.File) (<-chan struct{}, <-chan string) {
	waiting := make(chan struct{})
	saw := make(chan string, 1)

	go func() {
		var shown strings.Builder

		buf := make([]byte, 4096)
		ready := false

		for {
			n, err := person.Read(buf)
			shown.Write(buf[:n])

			if !ready && strings.Contains(shown.String(), "Ctrl+D when done: ") {
				close(waiting)

				ready = true
			}

			if err != nil {
				saw <- shown.String()

				return
			}
		}
	}()

	return waiting, saw
}

func assertHidden(ctx context.Context, t *testing.T, saw <-chan string, paste string) {
	t.Helper()

	select {
	case shown := <-saw:
		if strings.Contains(shown, paste) || strings.Contains(shown, paste[:32]) {
			t.Fatal("the terminal echoed the paste")
		}

		for _, want := range []string{"it stays hidden", "Enter", "Ctrl+D"} {
			if !strings.Contains(shown, want) {
				t.Errorf("prompt missing %q: %q", want, shown)
			}
		}
	case <-ctx.Done():
		t.Fatal("the terminal did not close")
	}
}

func openTerminal(t *testing.T) (*os.File, *os.File) {
	t.Helper()

	person, screen, err := pty.Open()
	for tries := 0; err != nil && !errors.Is(err, pty.ErrUnsupported) && tries < 100; tries++ {
		person, screen, err = pty.Open()
	}

	if errors.Is(err, pty.ErrUnsupported) {
		t.Skip(err)
	}

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _, _ = screen.Close(), person.Close() })

	return person, screen
}

func longPaste(t *testing.T) string {
	t.Helper()

	const repeats = 2100

	paste, err := (joinstring.JoinString{
		Address: testServer, TrustDomain: testDomain,
		TrustBundle: []byte(`{"padding":"` + strings.Repeat("p", repeats) + `"}`),
		JoinToken:   spiffe.NewSecret(fixtureProof),
	}).Encode("afakt_af_")
	if err != nil || len(paste) < repeats {
		t.Fatal("could not make a long paste")
	}

	return paste
}

func wantCode(t *testing.T, err error, want string) {
	t.Helper()

	if code, _ := cli.ErrorCode(err); code != want {
		t.Fatalf("error code = %q, want %q", code, want)
	}
}

func confirmPaste(ctx context.Context, t *testing.T, done <-chan error) {
	t.Helper()

	select {
	case err := <-done:
		if code, _ := cli.ErrorCode(err); code != "not-confirmed" {
			t.Fatal("the valid paste did not reach the confirmation")
		}
	case <-ctx.Done():
		t.Fatal("the paste did not reach the command")
	}
}
