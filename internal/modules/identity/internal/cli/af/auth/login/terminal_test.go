// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package login_test

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/af/auth/login"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

func TestTerminalPaste(t *testing.T) {
	t.Parallel()

	person, screen, paste := terminalInput(t)

	opts := login.Options{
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
		Ask: func(_ context.Context, _ cli.OutputMode, text, question string) (bool, error) {
			if !strings.Contains(text, "https://af.example.test:8444") || question != "Sign in?" {
				t.Error("the long paste did not decode to the expected server")
			}

			return false, nil
		},
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	request := login.Request{
		Mode: cli.OutputMode{Format: cli.ModeHuman, Agent: false}, Out: io.Discard,
		Width: 0, Pipe: false, Yes: false, KeyInFile: false, File: "",
	}
	pipe := request
	pipe.Pipe = true

	wantCode(t, login.Run(ctx, opts, pipe), "terminal-stdin")

	done := make(chan error, 1)
	waiting, saw := terminalOutput(person)

	go func() { done <- login.Run(ctx, opts, request) }()

	select {
	case <-waiting:
	case err := <-done:
		t.Fatalf("login left the terminal before prompting: %v", err)
	case <-ctx.Done():
		t.Fatal("no prompt")
	}

	_, err := io.WriteString(person, "\x1b[200~"+paste+"\x1b[201~\r")
	if err != nil {
		t.Fatal(err)
	}

	confirmPaste(ctx, t, done)

	assertHidden(ctx, t, saw, paste)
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

			if !ready && strings.Contains(shown.String(), "Ctrl+D.") {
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
	case <-ctx.Done():
		t.Fatal("the terminal did not close")
	}
}

func terminalInput(t *testing.T) (*os.File, *os.File, string) {
	t.Helper()

	person, screen, err := pty.Open()
	if errors.Is(err, pty.ErrUnsupported) {
		t.Skip(err)
	}

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _, _ = screen.Close(), person.Close() })

	const repeats = 2100

	paste, err := (joinstring.JoinString{
		Address: "https://af.example.test:8444", TrustDomain: "example.test",
		TrustBundle: []byte(`{"padding":"` + strings.Repeat("p", repeats) + `"}`),
		JoinToken:   spiffe.NewSecret(fixtureProof),
	}).Encode("afakt_af_")
	if err != nil || len(paste) < repeats {
		t.Fatalf("could not make a long paste: %v", err)
	}

	return person, screen, paste
}

func wantCode(t *testing.T, err error, want string) {
	t.Helper()

	if code, _ := cli.ErrorCode(err); code != want {
		t.Fatalf("error = %v, want %s", err, want)
	}
}

func confirmPaste(ctx context.Context, t *testing.T, done <-chan error) {
	t.Helper()

	select {
	case err := <-done:
		if code, _ := cli.ErrorCode(err); code != "not-confirmed" {
			t.Fatalf("the valid paste did not reach the confirmation: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("the paste did not reach the command")
	}
}
