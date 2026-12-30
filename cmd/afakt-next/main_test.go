// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/pflag"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

// started runs one command line in this process, without an environment.
func started(t *testing.T, args ...string) (int, string, string) {
	t.Helper()

	var stdout, stderr strings.Builder

	status := run(t.Context(), cli.Process{
		Args: args, Stdin: strings.NewReader(""), Stdout: &stdout, Stderr: &stderr,
		LookupEnv: func(string) (string, bool) { return "", false }, Version: "v1.2.3",
	})

	return status, stdout.String(), stderr.String()
}

func TestStart(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		args           string
		status         int
		stdout, stderr string
	}{
		{"--version", 0, "v1.2.3\n", ""},
		{"version", 0, "v1.2.3\n", ""},
		{"version --json", 0, `{"schema_version":"v1","version":"v1.2.3"}` + "\n", ""},
		{"--wrong", 1, "", "error: usage: unknown flag: --wrong\n"},
		{"wrong", 1, "", `error: usage: unknown command "wrong" for "afakt"` + "\n"},
	} {
		status, stdout, stderr := started(t, strings.Fields(test.args)...)
		if status != test.status || stdout != test.stdout || stderr != test.stderr {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", test.args, status, stdout, stderr)
		}
	}
}

// The socket has no default, and comes from the flag before the variable.
func TestSocket(t *testing.T) {
	t.Parallel()

	const relative, absolute, refused = "server.sock", "/run/server.sock", "socket-not-absolute"

	for _, test := range []struct{ flag, variable, code string }{
		{"", "", "socket-required"},
		{relative, "", refused},
		{"", relative, refused},
		{relative, absolute, refused},
		{absolute, relative, ""},
		{"", absolute, ""},
	} {
		var process cli.Process

		process.LookupEnv = func(key string) (string, bool) {
			return test.variable, key == "AFAKT_SOCKET" && test.variable != ""
		}

		flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
		addFlags(flags)

		if test.flag != "" {
			err := flags.Set("socket", test.flag)
			if err != nil {
				t.Fatal(err)
			}
		}

		_, err := connections(process, flags)()
		if code, _ := cli.ErrorCode(err); code != test.code || (err != nil) != (test.code != "") {
			t.Errorf("--socket %q and %q: %v", test.flag, test.variable, err)
		}
	}
}

// shortFolder returns a folder for a Unix socket. Bazel's test folder can be too long for one.
func shortFolder() (string, error) { return os.MkdirTemp("/tmp", "afakt") }

// A request can hold a secret, so it goes only to a process of the same user.
func TestSameUser(t *testing.T) {
	t.Parallel()

	folder, err := shortFolder()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", filepath.Join(folder, "s"))
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	t.Cleanup(func() { _ = listener.Close() })

	at := &net.UnixAddr{Name: listener.Addr().String(), Net: "unix"}

	conn, err := net.DialUnix(at.Net, nil, at)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	t.Cleanup(func() { _ = conn.Close() })

	err = sameUser(conn)
	if err != nil {
		t.Errorf("refused a socket of the same user: %v", err)
	}
}
