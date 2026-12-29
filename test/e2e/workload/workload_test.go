// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

const (
	runLimit = 2 * time.Minute
	profile  = `{"ref":"claude-code:try","state":"ready","revision":1}`

	localRun = "workload run --local --rm --interactive --llm-profile try --image alpine:3.23 -- sh -c"

	// The guest asks for a private address, and says so. Then it waits, and asks for
	// the model.
	guestScript = `wget -T 5 -O- http://10.254.254.254:81/ 2>&1; echo tried; read -r _
wget -T 20 -S --no-check-certificate -O- https://llm.afakt.internal/ 2>&1; true`
)

// socket listens at path until the test ends.
func socket(t *testing.T, path string) net.Listener {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", path)
	if err != nil {
		panic(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	return listener
}

// home fills a folder with the release files and a stand-in for the server, which has
// one LLM profile. It returns the folder and the environment that uses only that.
func home(t *testing.T) (string, []string) {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "afakt-") //nolint:usetesting // Short socket paths.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	for name, variable := range map[string]string{
		"afakt": "AFAKT_TEST_CLI", "afakt-workload": "AFAKT_TEST_SUPERVISOR",
		"cloud-hypervisor": "AFAKT_TEST_HYPERVISOR",
	} {
		//nolint:gosec // Bazel says where the program is.
		program, readErr := os.ReadFile(testkit.Binary(t, os.Getenv(variable)))
		//nolint:gosec // Programs have to be executable.
		err = errors.Join(err, readErr, os.WriteFile(filepath.Join(dir, name), program, 0o700))
	}

	config := filepath.Join(dir, "afakt.toml")
	server := httptest.NewUnstartedServer(http.HandlerFunc(
		func(writer http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(writer, profile) },
	))
	_ = server.Listener.Close()
	server.Listener = socket(t, filepath.Join(dir, "api"))
	server.Start()
	t.Cleanup(server.Close)

	err = errors.Join(err, os.MkdirAll(filepath.Join(dir, "s", "afakt"), 0o700),
		os.WriteFile(config, []byte("[server]\nsocket = '"+filepath.Join(dir, "api")+"'\n"), 0o600))
	if err != nil {
		t.Fatal(err)
	}

	return dir, append(os.Environ(), "HOME="+dir, "AFAKT_CONFIG="+config,
		"XDG_CACHE_HOME="+filepath.Join(dir, "c"), "XDG_DATA_HOME="+filepath.Join(dir, "d"),
		"XDG_STATE_HOME="+filepath.Join(dir, "s"), "XDG_RUNTIME_DIR="+filepath.Join(dir, "r"))
}

// TestSupervisorConnections checks that afakt-workload connects both ways out of a
// real guest: the one to public addresses, and the one to the model.
func TestSupervisorConnections(t *testing.T) {
	t.Parallel()

	dir, environment := home(t)
	models := socket(t, filepath.Join(dir, "s", "afakt", "link.sock"))

	arguments := append(strings.Fields(localRun), guestScript)
	//nolint:gosec // The program under test.
	run := exec.CommandContext(t.Context(), filepath.Join(dir, "afakt"), arguments...)
	run.Env, run.Stderr = environment, os.Stderr

	input, err := run.StdinPipe()
	if err != nil {
		panic(err)
	}

	output, err := run.StdoutPipe()
	if err != nil {
		panic(err)
	}

	err = run.Start()
	if err != nil {
		t.Fatal(err)
	}

	stop := time.AfterFunc(runLimit, func() { _ = run.Process.Kill() })
	defer stop.Stop()

	before := readUntil(t, output, "tried\n")
	logs := supervisorLogs(t, dir)

	// The server goes away after the check at the start, and takes its socket along.
	_ = models.Close()

	_, err = io.WriteString(input, "\n")
	after, readErr := io.ReadAll(output)

	err = errors.Join(err, readErr, run.Wait())
	if err != nil {
		t.Errorf("run: %v", err)
	}

	// Without the public connection, the refusal has another reason and no rule.
	const refusal = "refused a connection of the guest name=10.254.254.254 port=81 " +
		"protocol=tcp rule=\"private address\" "
	if !strings.Contains(logs, refusal) {
		t.Errorf("the guest got %q, and the supervisor's log has no refusal:\n%s", before, logs)
	}

	if !strings.Contains(string(after), " 503 ") {
		t.Errorf("a request without the server got %q, want the status 503", after)
	}
}

// readUntil returns what comes up to and with end.
func readUntil(t *testing.T, output io.Reader, end string) string {
	t.Helper()

	var text strings.Builder

	for next := make([]byte, 1); !strings.HasSuffix(text.String(), end); {
		_, err := output.Read(next)
		if err != nil {
			t.Fatalf("the guest ended early, after %q: %v", text.String(), err)
		}

		text.Write(next)
	}

	return text.String()
}

func supervisorLogs(t *testing.T, dir string) string {
	t.Helper()

	names, err := filepath.Glob(filepath.Join(dir, "s", "afakt", "*.log"))
	if err != nil || len(names) == 0 {
		t.Fatalf("no log of a supervisor: %v", err)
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
