// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/creack/pty"
	"github.com/rogpeppe/go-internal/testscript"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

//go:embed testdata/*.txt
var scripts embed.FS

func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){"lose-terminal": loseTerminal})
}

// loseTerminal runs its arguments, a shell in a workload, on a terminal. It closes the
// terminal once the shell has written its process ID to the file shell.
func loseTerminal() {
	master, slave, err := pty.Open()
	if err != nil {
		fail(err)
	}

	err = pty.Setsize(slave, &pty.Winsize{Rows: 31, Cols: 97, X: 0, Y: 0})
	if err != nil {
		fail(err)
	}

	// The terminal isn't the one of its session, or the hangup signal could end it before
	// it reads the end of its input.
	client := exec.Command(os.Args[1], os.Args[2:]...) //nolint:gosec,noctx // The script limits it.
	client.Stdin, client.Stdout, client.Stderr = slave, slave, os.Stderr

	client.Env = append(os.Environ(), "TERM=xterm-256color")

	err = errors.Join(client.Start(), slave.Close(), until(master, "$ "))
	if err != nil {
		fail(err)
	}

	_, err = master.WriteString("echo $$ >shell; echo $TERM $(stty size) >seen; echo writ''ten\n")

	err = errors.Join(err, until(master, "written"), master.Close())
	if err != nil {
		fail(err)
	}

	_ = client.Wait() // The script looks at the shell and not at its client.
}

// until reads from the terminal until it has shown text.
func until(master *os.File, text string) error {
	var shown []byte

	for buffer := make([]byte, 1024); !bytes.Contains(shown, []byte(text)); {
		count, err := master.Read(buffer)
		if err != nil {
			return fmt.Errorf("wait for %q after %q: %w", text, shown, err)
		}

		shown = append(shown, buffer[:count]...)
	}

	return nil
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "lose-terminal:", err)
	os.Exit(1)
}

func TestLocalRun(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Keep hypervisor socket paths short.

	params, cli := testkit.CommandScripts(t, "afakt", os.Getenv("AFAKT_TEST_CLI"), scripts)
	supervisor := testkit.Binary(t, os.Getenv("AFAKT_TEST_SUPERVISOR"))
	hypervisor := testkit.Binary(t, os.Getenv("AFAKT_TEST_HYPERVISOR"))
	params.Setup = func(env *testscript.Env) error {
		env.Setenv("CLI", cli)
		env.Setenv("SUPERVISOR", supervisor)
		env.Setenv("HYPERVISOR", hypervisor)

		return nil
	}

	testscript.Run(t, params)
}
