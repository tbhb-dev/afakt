// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktnext_test

import (
	"cmp"
	"context"
	"embed"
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
	"github.com/rogpeppe/go-internal/testscript"
	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/platform/testutil"
)

// Bazel stamps the test and the programs with the same build label.
var version = "dev"

//go:embed testdata/*.txt
var scripts embed.FS

// The scripts run each built program as a person does. The tests in cmd/*-next run a
// program's code inside the test, so only these see the label that the build stamps.
func TestScripts(t *testing.T) {
	t.Parallel()

	params, _ := testutil.CommandScripts(
		t, "afakt-next", os.Getenv("AFAKT_NEXT_TEST_BINARY"), scripts,
	)
	// A worker's data directory must leave space for its socket on macOS.
	params.WorkdirRoot = shortFolder(t)

	for name, variable := range map[string]string{
		"afakt-server-next": "AFAKT_SERVER_NEXT_TEST_BINARY",
		"afakt-worker-next": "AFAKT_WORKER_NEXT_TEST_BINARY",
	} {
		params.Cmds[name] = testutil.Command(name, testutil.Binary(t, os.Getenv(variable)))
	}

	params.Setup = func(env *testscript.Env) error {
		label := cmp.Or(version, "dev") + "\n"

		return os.WriteFile(filepath.Join(env.WorkDir, "label"), []byte(label), 0o600)
	}

	testscript.Run(t, params)
}

// A person pastes their token again during the check, and presses Ctrl+C. A made-up server
// types for them, at the time when the value is there. Only a real terminal shows what's
// left at the end, on the screen and for the next program.
func TestSignInHidesInput(t *testing.T) {
	t.Parallel()

	keyboard, terminal, err := pty.Open()
	if errors.Is(err, pty.ErrUnsupported) {
		t.Skip(err)
	}

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = errors.Join(keyboard.Close(), terminal.Close()) })

	folder := shortFolder(t)
	socket := filepath.Join(folder, "server.sock")

	before, err := term.GetState(int(terminal.Fd()))
	if err != nil {
		t.Fatal(err)
	}

	signInServer(t, socket, keyboard)

	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()

	closeTerminal := context.AfterFunc(ctx, func() {
		_ = errors.Join(keyboard.Close(), terminal.Close())
	})
	defer closeTerminal()

	binary := testutil.Binary(t, os.Getenv("AFAKT_NEXT_TEST_BINARY"))
	args := []string{"--socket", socket, "secret", "create", "claude-code-oauth-token", "primary"}
	cmd := exec.CommandContext(ctx, binary, args...) // #nosec G204 G702 -- Test binary.
	cmd.Env = []string{"HOME=" + folder, "NO_COLOR=1"}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = terminal, terminal, terminal

	err = cmd.Start()
	if err != nil {
		t.Fatal(err)
	}

	screen := readUntil(keyboard, "when done): ")
	_, _ = keyboard.WriteString("\x1b[200~token\x1b[201~\r")
	waitErr := cmd.Wait()
	after, stateErr := term.GetState(int(terminal.Fd()))
	_, _ = keyboard.WriteString("next\n")
	screen += readUntil(keyboard, "next\r\n")
	left := readUntil(terminal, "next\n")

	if left != "next\n" || strings.Contains(screen, "twice") || !reflect.DeepEqual(after, before) ||
		!strings.Contains(screen, "error: interrupted:") ||
		cmd.ProcessState.ExitCode() != 2 {
		t.Errorf("%s, screen %q, then the next program read %q: %v",
			cmd.ProcessState, screen, left, errors.Join(waitErr, stateErr, ctx.Err()))
	}
}

// signInServer accepts the dry run, then interrupts the terminal during the save.
func signInServer(t *testing.T, socket string, keyboard *os.File) {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}

	handle := func(answer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.Path != "/api/v1/secrets" {
			http.NotFound(answer, request)

			return
		}

		// The dry run comes before the prompt, and has no value.
		if !request.URL.Query().Has("dryRun") {
			_, _ = io.Copy(io.Discard, request.Body)
			_, _ = keyboard.WriteString("twice\r\x03twice\r")

			<-request.Context().Done()
		}

		answer.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(answer, "{}")
	}
	//nolint:gosec,exhaustruct_v5 // Only the command connects.
	server := &http.Server{Handler: http.HandlerFunc(handle)}

	go func() { _ = server.Serve(listener) }()

	t.Cleanup(func() { _ = server.Close() })
}

func shortFolder(t *testing.T) string {
	t.Helper()

	folder, err := testutil.ShortFolder("afakt")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	return folder
}

// readUntil returns what comes from a terminal, up to end.
func readUntil(terminal io.Reader, end string) string {
	var seen strings.Builder

	for err := error(nil); err == nil && !strings.HasSuffix(seen.String(), end); {
		_, err = io.CopyN(&seen, terminal, 1)
	}

	return seen.String()
}
