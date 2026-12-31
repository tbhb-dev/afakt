// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package terminal_test

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"github.com/creack/pty"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/terminal"
)

const (
	opensEnv = "AFAKT_TEST_OPENS"
	opened   = "opened the terminal"
	none     = "no terminal"
)

// open runs in a process of its own. It writes to the terminal that it finds, or says on
// standard output that there's none.
func open(t *testing.T) {
	t.Helper()

	keyboard, screen, err := terminal.Open()
	if err != nil {
		_, _ = os.Stdout.WriteString(none + "\n")

		return
	}

	defer func() { _, _ = keyboard.Close(), screen.Close() }()

	_, err = screen.WriteString(opened + "\n")
	must(t, errors.Join(err, terminal.Check(int(keyboard.Fd()))))
}

// child is [TestOpen] in a process of its own, which ends itself after a minute. It isn't
// made with exec.Command, which the linter refuses for a path in a variable.
func child(t *testing.T) *exec.Cmd {
	t.Helper()

	program, err := os.Executable()
	must(t, err)

	cmd := new(exec.Cmd)
	cmd.Path = program
	cmd.Args = []string{program, "-test.run=^TestOpen$", "-test.timeout=1m"}

	cmd.Env = append(os.Environ(), opensEnv+"=1")

	return cmd
}

// Open finds the terminal that the program runs at, also with pipes as input and output,
// and fails for a program that runs at none.
func TestOpen(t *testing.T) {
	t.Parallel()

	if os.Getenv(opensEnv) != "" {
		open(t)

		return
	}

	alone := child(t)
	alone.SysProcAttr = new(syscall.SysProcAttr)
	alone.SysProcAttr.Setsid = true // A session without a terminal.
	out, err := alone.Output()
	must(t, err)

	if !strings.Contains(string(out), none) {
		t.Errorf("without a terminal: %q", out)
	}

	attached := child(t)
	master, tty, err := pty.Open()

	if errors.Is(err, pty.ErrUnsupported) {
		t.Skip("this system has no pseudo-terminal")
	}

	must(t, err)

	defer func() { _ = master.Close() }()

	var piped strings.Builder

	// Its input and output are pipes, and the terminal is only its controlling one.
	attached.Stdin, attached.Stdout = strings.NewReader(""), &piped
	attached.ExtraFiles = []*os.File{tty}
	attached.SysProcAttr = new(syscall.SysProcAttr)
	attached.SysProcAttr.Setsid, attached.SysProcAttr.Setctty = true, true
	attached.SysProcAttr.Ctty = 3 // The first of the extra files.

	must(t, attached.Start())
	must(t, tty.Close())

	screen := make(chan string, 1)

	go func() {
		data, _ := io.ReadAll(master) // It ends with an error once the child has gone.
		screen <- string(data)
	}()

	must(t, attached.Wait())

	if got := <-screen; !strings.Contains(got, opened) || strings.Contains(piped.String(), none) {
		t.Errorf("at a terminal, it showed %q and said %q", got, piped.String())
	}
}
