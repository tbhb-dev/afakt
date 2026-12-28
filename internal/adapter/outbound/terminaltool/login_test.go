// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package terminaltool_test

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// The script runs on the host, with a temporary file in place of /etc/passwd.
func TestLoginShell(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	userShell := filepath.Join(dir, "user-shell")

	//nolint:gosec // The test runs this stand-in for a login shell.
	err := os.WriteFile(userShell, []byte("#!/bin/sh\necho \"user-shell $1 $TERM\"\n"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct{ name, shell, terminalType, want string }{
		{name: "user's shell", shell: userShell, terminalType: xterm, want: "user-shell -l xterm\n"},
		{name: "unset TERM", shell: userShell, terminalType: "", want: "user-shell -l dumb\n"},
		{name: "fallback", shell: filepath.Join(dir, "absent"), terminalType: xterm, want: "/bin/sh xterm\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			checkLoginShell(t, test.shell, test.terminalType, test.want)
		})
	}
}

// loginScript returns the script that a shell's guest starts.
func loginScript(t *testing.T) string {
	t.Helper()

	_, slave := openSized(t)

	var script string

	guest := shellGuest{
		Guest: nil,
		start: func(_ context.Context, cmd workload.Command, _ io.Writer) (app.Process, error) {
			script = cmd.Args[2]

			return nil, io.ErrClosedPipe
		},
	}

	_, err := interact(t.Context(), guest, slave, io.Discard, io.Discard, nil)
	if !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}

	return script
}

func checkLoginShell(t *testing.T, userShell, terminalType, want string) {
	t.Helper()

	const passwdPath = "/etc/passwd"

	loginShell := loginScript(t)

	if strings.Count(loginShell, passwdPath) != 1 {
		t.Fatalf("login shell script: %s", loginShell)
	}

	dir := t.TempDir()
	passwd := filepath.Join(dir, "passwd")
	entry := "other:x:4294967294:0::/:/usr/bin/false\n" +
		"user:x:" + strconv.Itoa(os.Getuid()) + ":0::/:" + userShell + "\n"

	err := os.WriteFile(passwd, []byte(entry), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	script := strings.Replace(loginShell, passwdPath, passwd, 1)
	//nolint:gosec // The script and its arguments come from this test.
	command := exec.CommandContext(t.Context(), "/bin/sh", "-c", script, "sh", terminalType)
	command.Env = []string{"HOME=" + dir, "PATH=/usr/bin:/bin"}
	command.Stdin = strings.NewReader("echo \"$0 $TERM\"\n")

	output, err := command.Output()
	if err != nil || !strings.HasSuffix(string(output), want) {
		t.Fatalf("login shell output %q, error %v, want %q", output, err, want)
	}
}
