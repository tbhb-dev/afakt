// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afakt_test exercises the linked afakt binary.
package afakt_test

import (
	"bytes"
	"cmp"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/rogpeppe/go-internal/testscript"
	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/driver/process"
	"go.tbhb.dev/afakt/internal/support/testkit"
)

// Bazel stamps the test and the binary with the same build label.
var version = "dev"

//go:embed testdata/*.txt
var scripts embed.FS

const (
	isWindows = runtime.GOOS == "windows"
	isDarwin  = runtime.GOOS == "darwin"

	// The server stopped in 1.1 s idle, 1.8 s on two busy cores and 3.9 s on one.
	// Allow at least three times the slowest shutdown for busy CI runners.
	shutdownTimeout = 12 * time.Second
)

func TestScripts(t *testing.T) {
	t.Parallel()

	params, binary := testkit.CommandScripts(t, "afakt", os.Getenv("AFAKT_TEST_BINARY"), scripts)

	// A release has its programs in one folder. Bazel builds each in its own, and
	// afakt looks beside itself, whatever link led to it. The scripts' own afakt
	// has no other program beside it.
	release := t.TempDir()
	binary = install(t, release, binary, "afakt")
	params.Cmds["installed"] = testkit.Command("installed", binary)

	services := installServices(t, release, params.Cmds)

	older := "" // The configuration of an older server. Windows has no socket for one.

	if !isWindows {
		older = testkit.OldServer(t, "v0.0.1")

		// A socket's path has a limit, and Bazel's own folder is too long for it.
		root, err := os.MkdirTemp("/tmp", "afakt") //nolint:usetesting // See above.
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = os.RemoveAll(root) })

		params.WorkdirRoot = root
	}

	params.Setup = func(env *testscript.Env) error {
		env.Setenv("AFAKT_NO_USER_CONFIG", "true")
		env.Setenv("OLDER_SERVER", older)
		env.Setenv("PROGRAM", binary) // For a shell, which can redirect a stream to the terminal.

		service := new(serviceProcess)
		env.Values["service"] = service
		env.Defer(func() { _ = service.kill() }) // Only a failed script still runs one.

		label := cmp.Or(version, "dev") + "\n"

		return os.WriteFile(filepath.Join(env.WorkDir, "label"), []byte(label), 0o600)
	}

	params.Cmds["healthy"] = func(script *testscript.TestScript, neg bool, args []string) {
		if neg || len(args) == 0 {
			script.Fatalf("usage: healthy SERVICE [start] [flags], or healthy afakt-SERVICE")
		}

		program, name := binary, args[0]
		if path, ok := services[name]; ok {
			program, name, args = path, strings.TrimPrefix(name, "afakt-"), args[1:]
		}

		service := scriptService(script)
		service.start(t.Context(), script, program, name, args)
	}
	params.Cmds["stopservice"] = func(script *testscript.TestScript, neg bool, args []string) {
		if neg || len(args) != 0 {
			script.Fatalf("usage: stopservice")
		}

		service := scriptService(script)
		service.stop(t, script)
	}

	testscript.Run(t, params)
}

// A person pastes their token again during the check, and presses Ctrl+C. A made-up server
// types for them, because a real one checks tokens only on a Mac. Only a real terminal shows
// what's left at the end, on the screen and for the next program.
func TestSignInHidesInput(t *testing.T) {
	t.Parallel()

	keyboard, terminal, err := pty.Open()
	if errors.Is(err, pty.ErrUnsupported) {
		t.Skip(err)
	}

	folder := shortFolder(t)
	before, stateErr := term.GetState(int(terminal.Fd()))
	listener, listenErr := new(net.ListenConfig).Listen(t.Context(), "unix", folder+"/s")
	config := []byte("[server]\nsocket = '" + folder + "/s'\n")

	err = errors.Join(err, stateErr, listenErr, os.WriteFile(folder+"/toml", config, 0o600))
	if err != nil {
		t.Fatal(err)
	}

	handle := func(answer http.ResponseWriter, request *http.Request) {
		if request.Method+request.RequestURI == "POST/api/v1/secrets" {
			_, _ = io.Copy(io.Discard, request.Body)
			_, _ = keyboard.WriteString("twice\r\x03twice\r")

			<-request.Context().Done()
		}

		_, _ = io.WriteString(answer, "{}")
	}
	//nolint:gosec,exhaustruct_v5 // Only the command connects.
	server := &http.Server{Handler: http.HandlerFunc(handle)}

	go func() { _ = server.Serve(listener) }()

	defer func() { _ = server.Close() }()

	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()

	context.AfterFunc(ctx, func() { _ = terminal.Close() }) // Ends a read of the keyboard's side.

	binary := testkit.Binary(t, os.Getenv("AFAKT_TEST_BINARY"))
	args := []string{"llm", "profile", "create", "claude-code", "primary"}
	cmd := exec.CommandContext(ctx, binary, args...) // #nosec G204 G702 -- Test binary.
	cmd.Env = []string{"AFAKT_CONFIG=" + folder + "/toml", "HOME=" + folder}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = terminal, terminal, terminal

	err = cmd.Start()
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
			cmd.ProcessState, screen, left, errors.Join(err, stateErr))
	}
}

// readUntil returns what comes from a terminal, up to end.
func readUntil(terminal io.Reader, end string) string {
	var seen strings.Builder

	for err := error(nil); err == nil && !strings.HasSuffix(seen.String(), end); {
		_, err = io.CopyN(&seen, terminal, 1)
	}

	return seen.String()
}

// install copies the program at path into folder, and returns its new path.
func install(t *testing.T, folder, path, name string) string {
	t.Helper()

	target := filepath.Join(folder, name+filepath.Ext(path)) // It's .exe on Windows.

	//nolint:gosec // Bazel supplies this path, and a program has to be executable.
	content, readErr := os.ReadFile(path)
	//nolint:gosec // See above.
	err := errors.Join(readErr, os.WriteFile(target, content, 0o700))
	if err != nil {
		t.Fatal(err)
	}

	return target
}

// installServices copies the program of each service into folder, and makes it a
// command of the scripts. It returns the new paths by the programs' names.
func installServices(
	t *testing.T,
	folder string,
	cmds map[string]func(*testscript.TestScript, bool, []string),
) map[string]string {
	t.Helper()

	paths := make(map[string]string)

	for name, variable := range map[string]string{
		"afakt-server": "AFAKT_SERVER_TEST_BINARY",
		"afakt-worker": "AFAKT_WORKER_TEST_BINARY",
	} {
		paths[name] = install(t, folder, testkit.Binary(t, os.Getenv(variable)), name)
		cmds[name] = testkit.Command(name, paths[name])
	}

	return paths
}

func scriptService(script *testscript.TestScript) *serviceProcess {
	service, ok := script.Value("service").(*serviceProcess)
	if !ok {
		script.Fatalf("missing service process")
	}

	return service
}

type serviceProcess struct {
	cmd    *exec.Cmd
	cancel context.CancelFunc
	server *os.Process  // Set on Windows, where it runs beside afakt.
	ended  <-chan error // Gets the result of reading the rest of the log.
	stderr *bytes.Buffer
	home   string
}

// kill ends the service. It returns an error if the server doesn't end in time.
func (s *serviceProcess) kill() error {
	var err error

	if s.cancel != nil {
		_ = killTree(s.cmd)

		s.cancel()

		if s.server != nil {
			err = awaitEnd(s.server)
			s.server = nil
		}

		_ = s.cmd.Wait() // It also closes the log, so the reading of it ends.
		s.cancel = nil
	}

	if s.home != "" {
		_ = os.RemoveAll(s.home)
		s.home = ""
	}

	return err
}

// awaitEnd waits until the process has ended, and so has let go of the lock of its
// folder. The end of its log can come first: Windows closes the handles of a dying
// process one by one, and signals its end after the last.
func awaitEnd(server *os.Process) error {
	ended := make(chan error, 1)

	go func() {
		_, err := server.Wait()
		ended <- err
	}()

	select {
	case err := <-ended:
		return err
	case <-time.After(shutdownTimeout):
		return os.ErrDeadlineExceeded
	}
}

// killTree ends afakt and its server.
func killTree(cmd *exec.Cmd) error {
	if !process.Groups() {
		// There, afakt runs the server beside itself, and it outlives afakt.
		pid := strconv.Itoa(cmd.Process.Pid)
		//nolint:gosec // The ID is a number.
		_ = exec.CommandContext(context.Background(), "taskkill", "/T", "/F", "/PID", pid).Run()
	}

	return cmd.Process.Kill() //nolint:wrapcheck // Only os/exec reads it.
}

func (s *serviceProcess) stop(t *testing.T, script *testscript.TestScript) {
	t.Helper()

	if s.cancel == nil {
		script.Fatalf("no running service")
	}

	if !process.Groups() {
		t.Log("Skipped SIGTERM check because Windows cannot send SIGTERM to a child process.")

		err := s.kill()
		if err != nil {
			err = errors.Join(err, <-s.ended) // After this, nothing writes the log.
			script.Fatalf("no end of the server %s after its kill: %v\n%s",
				shutdownTimeout, err, s.stderr)
		}

		return
	}

	err := s.cmd.Process.Signal(syscall.SIGTERM)
	if err != nil {
		s.cancel()
	}

	timer := time.AfterFunc(shutdownTimeout, s.cancel)
	readErr := <-s.ended
	waitErr := s.cmd.Wait()
	timedOut := !timer.Stop()

	s.cancel()
	s.cancel = nil

	switch {
	case err != nil:
		script.Fatalf("SIGTERM: %v\n%s", err, s.stderr.String())
	case timedOut:
		script.Fatalf("still running %s after SIGTERM\n%s", shutdownTimeout, s.stderr.String())
	case waitErr != nil:
		script.Fatalf("want exit 0 after SIGTERM, got %v\n%s", waitErr, s.stderr.String())
	case readErr != nil:
		script.Fatalf("read stderr: %v\n%s", readErr, s.stderr.String())
	}
}

func (s *serviceProcess) start(
	ctx context.Context,
	script *testscript.TestScript,
	binary, name string,
	args []string,
) {
	if s.cancel != nil {
		script.Fatalf("stop the running service first")
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)

	args = append(args, "--port=0", "--no-user-config")
	cmd := exec.CommandContext(ctx, binary, args...) // #nosec G204 G702 -- Test binary.
	cmd.Dir = script.MkAbs(".")

	home := script.MkAbs("home")
	if !isWindows {
		// On a Mac, HOME holds link.sock and server.sock, and a script folder
		// can push them past 103 bytes.
		if s.home == "" {
			var err error

			s.home, err = os.MkdirTemp("/tmp", "h")
			if err != nil {
				cancel()
				script.Fatalf("home: %v", err)
			}
		}

		home = s.home
	}

	cmd.Env = []string{
		"AFAKT_CONFIG=" + script.Getenv("AFAKT_CONFIG"),
		// On Linux and macOS the default database is under HOME.
		"HOME=" + home,
	}

	if isWindows {
		// Windows finds LocalAppData independently of HOME.
		cmd.Env = append(cmd.Env, "AFAKT_STORAGE_ASSETS="+home)
	}

	logs, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		script.Fatalf("logs: %v", err)
	}

	err = cmd.Start()
	if err != nil {
		cancel()
		script.Fatalf("start: %v", err)
	}

	s.cmd, s.cancel, s.stderr = cmd, cancel, new(bytes.Buffer)

	entry, ended, err := testkit.AwaitTCP(io.TeeReader(logs, s.stderr))
	if err != nil {
		script.Fatalf("%s startup: %v", name, err)
	}

	s.ended = ended

	s.server = checkHealth(ctx, script, name, entry, cmd.Process.Pid)
}

// checkHealth fails the script unless the service is healthy. Where the server runs
// beside afakt, it returns a handle on the server, for kill to wait on.
func checkHealth(
	ctx context.Context,
	script *testscript.TestScript,
	service string,
	entry testkit.ServiceLog,
	pid int,
) *os.Process {
	if entry.Service != service || entry.Source != "--port" {
		script.Fatalf("unexpected config %+v", entry)
	}

	_, port, err := net.SplitHostPort(entry.Address)
	if err != nil {
		script.Fatalf("listen address: %v", err)
	}

	script.Setenv("AFAKT_SERVER_PORT", port)

	health, err := testkit.Get(ctx, entry.Address, "/healthz")
	if err != nil {
		script.Fatalf("%s health: %v", service, err)
	}

	// The watchdog looks at the process that the answer names.
	var answer struct {
		PID int `json:"pid"`
	}

	err = json.Unmarshal([]byte(health), &answer)
	// On Windows, afakt runs the server beside itself, as a process of its own.
	if err != nil || (!isWindows && answer.PID != pid) {
		script.Fatalf("%s health: process %d, want %d: %v", service, answer.PID, pid, err)
	}

	if process.Groups() {
		return nil // The server is the process that the test started.
	}

	server, err := os.FindProcess(answer.PID)
	if err != nil {
		script.Fatalf("%s process: %v", service, err)
	}

	return server
}
