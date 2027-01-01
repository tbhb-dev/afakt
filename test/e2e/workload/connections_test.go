// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

const (
	startLimit, runLimit = 30 * time.Second, 2 * time.Minute

	// The digest that images/base-alpine pins.
	image = "docker.io/library/alpine@sha256:" +
		"deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e"

	// The guest asks for a private address. Then it asks for the model as a harness
	// does, with what afakt put into its environment.
	guestScript = `cat; wget -T 5 -O- http://10.254.254.254:81/ 2>&1
wget -T 20 -S --no-check-certificate -O- \
  --header "Authorization: Bearer $CLAUDE_CODE_OAUTH_TOKEN" "$ANTHROPIC_BASE_URL/" 2>&1
exit 7`
)

var _ error = (*exec.ExitError)(nil) // So that errortype knows it's a pointer.

// installation is a folder with the shipped programs, and what they run with.
type installation struct {
	dir string
	env []string
}

func install(t *testing.T) installation {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "afakt-") //nolint:usetesting // Short socket paths.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	for name, variable := range map[string]string{
		"af-next":    "AFAKT_NEXT_TEST_AF",
		"afakt-next": "AFAKT_NEXT_TEST_CLI", "afakt-server-next": "AFAKT_NEXT_TEST_SERVER",
		"afakt-worker-next":         "AFAKT_NEXT_TEST_WORKER",
		"afakt-workload-next":       "AFAKT_NEXT_TEST_SUPERVISOR",
		"afakt-workload-proxy-next": "AFAKT_NEXT_TEST_PROXY",
		"cloud-hypervisor":          "AFAKT_TEST_HYPERVISOR",
	} {
		//nolint:gosec // Bazel says where the program is.
		program, err := os.ReadFile(testkit.Binary(t, os.Getenv(variable)))
		if err != nil {
			t.Fatal(err)
		}

		testkit.WriteProgram(t, filepath.Join(dir, name), program)
	}

	return installation{dir, []string{"HOME=" + dir, "PATH=" + os.Getenv("PATH")}}
}

func (i installation) command(ctx context.Context, name string, args ...string) *exec.Cmd {
	//nolint:gosec // The program under test.
	command := exec.CommandContext(ctx, filepath.Join(i.dir, name), args...)
	command.Env = i.env

	return command
}

// daemon runs a program until the test ends, with its log in the file name.log.
func (i installation) daemon(t *testing.T, name string, args ...string) {
	t.Helper()

	log, err := os.Create(filepath.Clean(filepath.Join(i.dir, name+".log")))
	if err != nil {
		t.Fatal(err)
	}

	command := i.command(t.Context(), name, args...)
	command.Stdout, command.Stderr, command.WaitDelay = log, log, startLimit
	command.Cancel = func() error { return command.Process.Signal(os.Interrupt) }

	err = errors.Join(command.Start(), log.Close())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = command.Wait() })
}

// ask runs the administration program against the server, until it succeeds.
func (i installation) ask(t *testing.T, input string, args ...string) []byte {
	t.Helper()

	for deadline := time.Now().Add(startLimit); ; time.Sleep(100 * time.Millisecond) {
		command := i.command(t.Context(), "afakt-next", args...)
		command.Stdin = strings.NewReader(input)

		output, err := command.Output()
		if err == nil {
			return output
		}

		if time.Now().After(deadline) {
			if exit, ok := errors.AsType[*exec.ExitError](err); ok {
				output = exit.Stderr
			}

			t.Fatalf("afakt %s: %v: %s", args, err, output)
		}
	}
}

// logs returns all files that match pattern in the installation.
func (i installation) logs(t *testing.T, pattern string) string {
	t.Helper()

	names, err := filepath.Glob(filepath.Join(i.dir, pattern))
	if err != nil || len(names) == 0 {
		t.Logf("no log %s: %v", pattern, err)
	}

	var all strings.Builder

	for _, name := range names {
		data, err := os.ReadFile(name) //nolint:gosec // The test's own folder.
		if err != nil {
			t.Fatal(err)
		}

		all.Write(data)
	}

	return all.String()
}

// freePort returns a port of this computer that nothing has for now. The server's
// APIs for workers and supervisors need one in their address.
func freePort(t *testing.T) string {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || listener == nil {
		t.Fatal(err)

		return "" // For the nil analyzer.
	}

	_, port, err := net.SplitHostPort(listener.Addr().String())

	err = errors.Join(err, listener.Close())
	if err != nil {
		t.Fatal(err)
	}

	return port
}

// start runs a server and a worker that has joined it. It returns the flag that names
// the server.
func (i installation) start(t *testing.T) string {
	t.Helper()

	data, key := filepath.Join(i.dir, "s"), filepath.Join(i.dir, "key")
	// Any 32 bytes in base64. It keeps nothing secret here.
	err := os.WriteFile(key, []byte(strings.Repeat("A", 43)+"=\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	apis := []string{"worker", "workload"}
	args := make([]string, 0, 2+3*len(apis)) // Two flags, and three for each API.
	args = append(args, "--data-dir="+data, "--secrets-key-file="+key)

	for _, api := range apis {
		port := freePort(t)
		args = append(args, "--"+api+"-api-origin=https://127.0.0.1:"+port,
			"--"+api+"-api-address=127.0.0.1", "--"+api+"-api-port="+port)
	}

	i.daemon(t, "afakt-server-next", args...)

	server, worker := "--socket="+filepath.Join(data, "server.sock"), filepath.Join(i.dir, "w")
	i.daemon(t, "afakt-worker-next", "--data-dir="+worker, "--key-in-file",
		"--link-socket="+filepath.Join(data, "link.sock"))

	var created struct {
		Token string `json:"token"`
	}

	err = json.Unmarshal(i.ask(t, "", server, "worker", "token", "create", "--json"), &created)
	if err != nil {
		t.Fatal(err)
	}

	i.ask(t, created.Token, server, "worker", "join", "-", "--yes", "--data-dir="+worker,
		"--name=test")

	return server
}

// TestSupervisorConnections checks that a workload runs in a real guest, and that it
// connects both ways out: the one to public addresses, and the one to the model.
func TestSupervisorConnections(t *testing.T) {
	t.Parallel()

	installed := install(t)
	server := installed.start(t)

	t.Cleanup(func() {
		if t.Failed() {
			t.Log(installed.logs(t, "*.log"), installed.logs(t, "w/logs/*.log"))
		}
	})

	ctx, cancel := context.WithTimeout(t.Context(), runLimit)
	defer cancel()

	run := installed.command(ctx, "af-next", server, "workload", "run", "--image="+image,
		"--memory=1GiB", "--vcpus=2", "--llm-profile=claude-code:try", "--interactive",
		"--", "sh", "-c", guestScript)
	run.Stdin, run.Stderr = strings.NewReader("piped\n"), os.Stderr

	output, err := run.Output()

	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok || exit.ExitCode() != 7 ||
		!strings.HasPrefix(string(output), "piped\n") {
		t.Fatalf("run: %v, with the output %q", err, output)
	}

	// Without the public connection, the refusal has another reason.
	const refusal = `name=10.254.254.254 port=81 unlogged=0 reason="connect to ` +
		`10.254.254.254: egress destination denied: `

	if logs := installed.logs(t, "w/logs/*.log"); !strings.Contains(logs, refusal) {
		t.Errorf("the guest got %q, and the supervisor's log has no refusal:\n%s", output, logs)
	}

	// The server has no such profile, so it answers and asks no provider.
	const asked, answer = `"profile":"claude-code:try"`, `"status":403,"reason":"profile-not-found"`

	logs := installed.logs(t, "afakt-server-next.log")
	if !strings.Contains(logs, asked) || !strings.Contains(logs, answer) ||
		!strings.Contains(string(output), " 403 ") {
		t.Errorf("the guest got %q, and the server got no request for the model:\n%s", output, logs)
	}
}
