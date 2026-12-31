// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/term"
)

const signInType = "claude-code-oauth-token"

// Safety: what a person types at the hidden prompt, or while the command waits for the
// server, never shows, the terminal comes back as it was, and the next program reads none
// of it.
func TestSignInHidesInput(t *testing.T) {
	t.Parallel()

	keyboard, terminal, err := pty.Open()
	if errors.Is(err, pty.ErrUnsupported) {
		t.Skip(err)
	}

	folder, folderErr := shortFolder("signin")

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	before, stateErr := term.GetState(int(terminal.Fd()))
	socket := filepath.Join(folder, "s")
	listener, listenErr := new(net.ListenConfig).Listen(t.Context(), "unix", socket)

	err = errors.Join(err, folderErr, stateErr, listenErr)
	if err != nil {
		t.Fatal(err)
	}

	serveWhileTyping(t, listener, keyboard)

	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()

	context.AfterFunc(ctx, func() { _ = terminal.Close() }) // Ends a read of the keyboard's side.

	binary, err := filepath.Abs(os.Getenv("AFAKT_NEXT_TEST_BIN"))
	if err != nil {
		t.Fatal(err)
	}

	// Not exec.Command, which the linter refuses for a path in a variable.
	cmd := new(exec.Cmd)
	cmd.Path = binary
	cmd.Args = []string{binary, socketOption, socket, "secret", createWord, signInType, "primary"}
	cmd.Env = []string{"HOME=" + folder}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = terminal, terminal, terminal

	err = cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	defer context.AfterFunc(ctx, func() { _ = cmd.Process.Kill() })()

	screen := readUntil(keyboard, "when done): ")
	_, _ = keyboard.WriteString("\x1b[200~token\x1b[201~\r")
	_ = cmd.Wait() // The state has its status.
	after, stateErr := term.GetState(int(terminal.Fd()))
	_, _ = keyboard.WriteString("next\n")
	screen += readUntil(keyboard, "next\r\n")
	left := readUntil(terminal, "next\n")

	if left != "next\n" || strings.Contains(screen, "twice") || !reflect.DeepEqual(after, before) ||
		cmd.ProcessState.ExitCode() != 2 {
		t.Errorf("%s, screen %q, then the next program read %q: %v",
			cmd.ProcessState, screen, left, stateErr)
	}
}

// serveWhileTyping answers on listener. A person types, interrupts, and types again while
// the create of a secret waits for its answer.
func serveWhileTyping(t *testing.T, listener net.Listener, keyboard io.Writer) {
	t.Helper()

	handle := func(answer http.ResponseWriter, request *http.Request) {
		if request.Method+request.RequestURI == "POST/api/v1/secrets" {
			_, _ = io.Copy(io.Discard, request.Body)
			_, _ = io.WriteString(keyboard, "twice\r\x03twice\r")

			<-request.Context().Done()
		}

		_, _ = io.WriteString(answer, "{}")
	}
	//nolint:gosec,exhaustruct_v5 // Only the command connects.
	server := &http.Server{Handler: http.HandlerFunc(handle)}

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(func() { _ = server.Close() })
}

// readUntil returns what comes from a terminal, up to end.
func readUntil(terminal io.Reader, end string) string {
	var seen strings.Builder

	for err := error(nil); err == nil && !strings.HasSuffix(seen.String(), end); {
		_, err = io.CopyN(&seen, terminal, 1)
	}

	return seen.String()
}
