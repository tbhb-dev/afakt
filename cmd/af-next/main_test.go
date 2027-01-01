// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rogpeppe/go-internal/testscript"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverclient"
	"go.tbhb.dev/afakt/internal/platform/testutil"
	clitest "go.tbhb.dev/afakt/internal/platform/testutil/cli"
)

type runCase struct {
	name   string
	args   []string
	env    map[string]string
	out    string
	stderr string
	status int
}

func runCases() []runCase {
	const (
		versionWord = "version"
		versionJSON = "{\"schema_version\":\"v1\",\"version\":\"test-build\"}\n"
		usageJSON   = "{\"code\":\"usage\",\"exit_code\":1,"
	)

	return []runCase{
		{"version flag", []string{"--version"}, nil, "test-build\n", "", 0},
		{"version command", []string{versionWord, "--json"}, nil, versionJSON, "", 0},
		{
			"agent output",
			[]string{versionWord},
			map[string]string{"AI_AGENT": "1"},
			versionJSON, "", 0,
		},
		{
			"wrong flag",
			[]string{"kb", "check", "--bad", "--json"},
			nil, "",
			usageJSON + "\"hint\":\"af kb check --help\",\"message\":\"unknown flag: --bad\"," +
				"\"schema_version\":\"v1\"}\n", 1,
		},
		{
			"invalid assembly",
			[]string{"kb", "assemble", "--plain"},
			nil, "",
			"error: usage: give --file or --id and use nonempty values\n", 1,
		},
		{"empty hook result", []string{"kb", "check", "--format", "hook"}, nil, "{}\n", "", 0},
	}
}

func TestRun(t *testing.T) {
	t.Parallel()

	for _, test := range runCases() {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var out, stderr bytes.Buffer

			process := cli.Process{
				Args:   test.args,
				Stdin:  strings.NewReader(`{"cwd":"/dev/null","hook_event_name":"PostToolUse"}`),
				Stdout: &out,
				Stderr: &stderr,
				LookupEnv: func(name string) (string, bool) {
					value, ok := test.env[name]

					return value, ok
				},
				Version: "test-build",
			}

			if status := run(t.Context(), process); status != test.status ||
				out.String() != test.out || stderr.String() != test.stderr {
				t.Errorf("run = (%d, %q, %q), want (%d, %q, %q)",
					status, &out, &stderr, test.status, test.out, test.stderr)
			}
		})
	}
}

// Liveness: a full standard error keeps a failed hook for 10 milliseconds and no longer.
func TestBlockedHookDiagnostic(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		reader, writer := io.Pipe()
		defer func() {
			_ = reader.Close()
			_ = writer.Close()
		}()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		start := time.Now()
		status := run(ctx, cli.Process{
			Args: []string{"agent", "check-command", "--bad"}, Stdin: reader, Stdout: io.Discard,
			Stderr: writer, Version: e2eVersion,
			LookupEnv: func(string) (string, bool) { return "", false },
		})

		synctest.Wait()

		if status != 2 || time.Since(start) != 10*time.Millisecond {
			t.Fatalf("exit %d after %v with blocked standard error", status, time.Since(start))
		}
	})
}

// The built program answers the present af's script of hook calls in the same way.
func TestCheckCommand(t *testing.T) {
	t.Parallel()

	binary := testutil.Binary(t, os.Getenv("AF_NEXT_TEST_BIN"))

	var params testscript.Params

	params.Files = []string{testutil.Runfile(t, "test/e2e/af/testdata/agent-check-command.txt")}
	params.Cmds = map[string]func(*testscript.TestScript, bool, []string){
		"af": testutil.Command("af", binary),
	}

	testscript.Run(t, params)
}

// Each command of the program has a name from the vocabulary of go-cli-007.
func TestCommandNames(t *testing.T) {
	t.Parallel()

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }

	root, flags, mode := newRoot(process)
	server := serverclient.New(process, root.PersistentFlags())

	err := registerModules(root, process, flags, mode, server)
	if err != nil {
		t.Fatal(err)
	}

	clitest.CheckTree(t, root)
}

// Inside a workload nothing names a socket, so every workload command refuses with
// socket-required before connecting anywhere. The present afakt's variables name none.
func TestWorkloadRequiresSocket(t *testing.T) {
	t.Parallel()

	present := map[string]string{"AFAKT_OUTPUT": "broken", "AFAKT_SOCKET": "/present.sock"}

	for _, env := range []map[string]string{nil, present} {
		for _, test := range []struct {
			args   string
			status int
		}{
			{"workload list", 1},
			{"workload view " + e2eWorkloadID, 1},
			{"workload logs " + e2eWorkloadID, 1},
			{"workload stop " + e2eWorkloadID, 1},
			{"workload create --image " + e2eImage, 1},
			{"workload run --image " + e2eImage + " -- echo hi", 125},
		} {
			var out, stderr strings.Builder

			status := run(t.Context(), cli.Process{
				Args: strings.Fields(test.args), Stdin: strings.NewReader(""),
				Stdout: &out, Stderr: &stderr, Version: e2eVersion,
				LookupEnv: func(key string) (string, bool) {
					value, set := env[key]

					return value, set
				},
			})
			if status != test.status || out.Len() != 0 ||
				!strings.HasPrefix(stderr.String(), "error: socket-required: ") {
				t.Errorf("%v %s: exit %d, stdout %q, stderr %q",
					env, test.args, status, &out, &stderr)
			}
		}
	}
}

// Inside a workload nothing names a socket, so agent run and agent result refuse with
// socket-required before connecting anywhere. A socket listens where the present afakt has
// its own, by its variable and by its default, and neither command may reach it.
func TestAgentRequiresSocket(t *testing.T) {
	t.Parallel()

	for _, args := range []string{
		"agent run --harness claude --llm-profile claude-code:primary --image " + e2eDigest +
			" -p hello",
		"agent result " + e2eLaunchID,
	} {
		listener, present := presentSocket(t)

		var out, stderr strings.Builder

		status := run(t.Context(), cli.Process{
			Args: strings.Fields(args), Stdin: strings.NewReader(""),
			Stdout: &out, Stderr: &stderr, Version: e2eVersion,
			LookupEnv: func(key string) (string, bool) {
				value, set := present[key]

				return value, set
			},
		})
		if status != 1 || out.Len() != 0 ||
			!strings.HasPrefix(stderr.String(), "error: socket-required: ") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", args, status, &out, &stderr)
		}

		if connected(t, listener) {
			t.Errorf("%s: connected to a socket that nobody named", args)
		}
	}
}

// presentSocket listens on a new socket, and returns the environment in which the present
// afakt would use it.
func presentSocket(t *testing.T) (net.Listener, map[string]string) {
	t.Helper()

	folder, err := testutil.ShortFolder(shortName)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	socket := filepath.Join(folder, "afakt", "server.sock")

	err = os.Mkdir(filepath.Dir(socket), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", socket)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	t.Cleanup(func() { _ = listener.Close() })

	return listener, map[string]string{"AFAKT_SOCKET": socket, "XDG_RUNTIME_DIR": folder}
}

// connected says whether anything connected to listener before this call. It connects and
// writes a mark, so the first connection that waits is another's or the one with the mark.
func connected(t *testing.T, listener net.Listener) bool {
	t.Helper()

	const mark = "?"

	own, err := new(net.Dialer).DialContext(t.Context(), "unix", listener.Addr().String())
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	defer func() { _ = own.Close() }()

	_, err = io.WriteString(own, mark)
	if err != nil {
		t.Fatal(err)
	}

	first, err := listener.Accept()
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	defer func() { _ = first.Close() }()

	// Another's connection can be open and silent.
	err = first.SetReadDeadline(time.Now().Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}

	got := make([]byte, len(mark))
	_, err = io.ReadFull(first, got)

	return err != nil || string(got) != mark
}
