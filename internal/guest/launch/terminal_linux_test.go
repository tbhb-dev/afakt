// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package launch_test

import (
	"encoding/json/v2"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/guest/launch"
)

// These tests need a real terminal and real processes, so they wait in real
// time, with a deadline for each wait.
const (
	patience = 20 * time.Second
	// aSecond is how long a stopped command may take to go on.
	aSecond = time.Second

	ctrlC, ctrlZ = "\x03", "\x1a"
)

// session is a launcher whose input and output are a terminal of its own.
type session struct {
	rapid.TB

	cmd      *exec.Cmd
	terminal *os.File
	output   string
}

// terminalRequest asks for a command that is a child of the launcher.
func terminalRequest(t *testing.T, command ...string) string {
	t.Helper()

	data, err := json.Marshal(
		launch.Request{Dir: "/", Command: command, Landlock: nil, Terminal: true},
	)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func start(test rapid.TB, cmd *exec.Cmd) *session {
	test.Helper()

	terminal, err := pty.Start(cmd)
	if err != nil {
		test.Fatal(err)
	}

	// Only then does a read keep to its deadline.
	err = unix.SetNonblock(int(terminal.Fd()), true)
	if err != nil {
		test.Fatal(err)
	}

	return &session{TB: test, cmd: cmd, terminal: terminal, output: ""}
}

// shell runs a script as the command.
func shell(t *testing.T, test rapid.TB, script string) *session {
	t.Helper()

	return start(test, command(t, "/usr/bin:/bin", terminalRequest(t, "/bin/sh", "-c", script)))
}

// read adds to the output until it has text, or until the terminal closes.
func (s *session) read(text string, limit time.Duration) bool {
	s.Helper()

	err := s.terminal.SetReadDeadline(time.Now().Add(limit))
	if err != nil {
		s.Fatal(err)
	}

	buffer := make([]byte, 4096)

	for text == "" || !strings.Contains(s.output, text) {
		count, err := s.terminal.Read(buffer)
		s.output += strings.ReplaceAll(string(buffer[:count]), "\r", "")

		if errors.Is(err, os.ErrDeadlineExceeded) {
			_ = s.cmd.Process.Kill()
			s.Fatalf("no %q within %s after %q", text, limit, s.output)
		}

		if err != nil {
			return false
		}
	}

	return true
}

// expect waits for text, and forgets the output up to it.
func (s *session) expect(text string, limit time.Duration) {
	s.Helper()

	if !s.read(text, limit) {
		s.Fatalf("the terminal closed after %q, before %q", s.output, text)
	}

	_, s.output, _ = strings.Cut(s.output, text)
}

func (s *session) send(keys string) {
	s.Helper()

	_, err := s.terminal.WriteString(keys)
	if err != nil {
		s.Fatal(err)
	}
}

// end returns the launcher's exit code, or -1 if a signal ended it.
func (s *session) end() int {
	s.Helper()
	s.read("", patience)

	_ = s.cmd.Wait()
	_ = s.terminal.Close()

	return s.cmd.ProcessState.ExitCode()
}

func (s *session) wantEnd(code int, output string) {
	s.Helper()

	if got := s.end(); got != code || !strings.Contains(s.output, output) {
		s.Errorf("exit code %d with %q, want %d with %q", got, s.output, code, output)
	}
}

func TestTerminalStop(t *testing.T) {
	t.Parallel()

	t.Run("Ctrl+C", func(t *testing.T) {
		t.Parallel()

		sleep := shell(t, t, "echo ready; exec sleep 100")
		sleep.expect("ready", patience)
		sleep.send(ctrlC)
		sleep.wantEnd(130, "")
	})
	t.Run("Ctrl+Z, then Ctrl+C", func(t *testing.T) {
		t.Parallel()

		// A stopped program would never get the INT.
		sleep := shell(t, t, "echo ready; exec sleep 100")
		sleep.expect("ready", patience)
		sleep.send(ctrlZ)
		sleep.expect("^Z", patience)
		sleep.send(ctrlC)
		sleep.wantEnd(130, "")
	})
	t.Run("stops itself", func(t *testing.T) {
		t.Parallel()

		program := shell(t, t, `trap 'echo resumed; exit 7' CONT; echo ready; kill -STOP $$
while :; do sleep 0.1; done`)
		program.expect("ready", patience)
		program.expect("resumed", aSecond)
		program.wantEnd(7, "")
	})
	t.Run("whole group", func(t *testing.T) {
		t.Parallel()

		// The shell waits for its child, which Ctrl+Z stops too.
		program := shell(t, t, `sh -c 'echo ready; read -r line; echo "got $line"'; exit 7`)
		program.expect("ready", patience)
		program.send(ctrlZ)
		program.expect("^Z", patience)
		program.send("words\n")
		program.expect("got words", aSecond)
		program.wantEnd(7, "")
	})
	t.Run("job in a shell", func(t *testing.T) {
		t.Parallel()

		cmd := command(t, "/usr/bin:/bin", terminalRequest(t, "/bin/sh", "-i"))
		cmd.Env = append(cmd.Env, "PS1=prompt>")
		jobs := start(t, cmd)
		// The quotes keep the echo of the keys from looking like the output.
		jobs.send("sh -c 'echo rea\"\"dy; exec cat'\n")
		jobs.expect("ready", patience)
		jobs.send(ctrlZ)
		jobs.expect("Stopped", patience)
		jobs.expect("prompt>", patience)
		jobs.send("fg\n")
		jobs.expect("exec cat", patience) // The shell names the job.
		jobs.expect("\n", patience)
		jobs.send("words\n")
		jobs.expect("words", patience) // The echo.
		jobs.expect("words", patience) // From cat.
		jobs.send(ctrlC)
		jobs.expect("prompt>", patience)
		jobs.send("exit 5\n")
		jobs.wantEnd(5, "")
	})
}

// The probe gives the terminal to a child that ends, and stops itself.
func TestTerminalForeground(t *testing.T) {
	t.Parallel()

	cmd := command(t, "/usr/bin:/bin",
		terminalRequest(t, self(t), "lend", "foreground", "stop", "foreground"))
	cmd.Env = append(cmd.Env, probeEnv+"=1")
	start(t, cmd).wantEnd(0,
		"lend: allowed\nforeground: refused\nstop: allowed\nforeground: allowed\n")
}

func TestTerminalExit(t *testing.T) {
	t.Parallel()

	t.Run("codes and signals", func(t *testing.T) {
		t.Parallel()
		rapid.Check(t, func(test *rapid.T) {
			code := rapid.IntRange(0, 255).Draw(test, "code")
			script := "exit " + strconv.Itoa(code)

			if rapid.Bool().Draw(test, "by signal") {
				number := rapid.SampledFrom([]syscall.Signal{
					unix.SIGHUP, unix.SIGINT, unix.SIGQUIT, unix.SIGABRT, unix.SIGKILL,
					unix.SIGUSR1, unix.SIGSEGV, unix.SIGPIPE, unix.SIGTERM,
				}).Draw(test, "signal")
				code, script = 128+int(number), "kill -"+strconv.Itoa(int(number))+" $$"
			}

			ended := shell(t, test, script)
			if got := ended.end(); got != code || ended.output != "" {
				test.Errorf("exit code %d with %q, want %d", got, ended.output, code)
			}
		})
	})

	for name, want := range map[string]struct {
		program string
		code    int
		line    string
	}{
		"missing":   {"/missing", 127, "afakt-launch: program not found"},
		"can't run": {"/etc/passwd", 126, "permission denied"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			start(t, command(t, "", terminalRequest(t, want.program))).wantEnd(want.code, want.line)
		})
	}

	t.Run("no terminal", func(t *testing.T) {
		t.Parallel()

		code, _, stderr := run(t, command(t, "/bin", terminalRequest(t, "sh", "-c", "exit 7")))
		if code != 125 || !strings.Contains(stderr, "on the terminal") {
			t.Errorf("exit code %d with %q, want 125", code, stderr)
		}
	})
}

// The probe has the launcher adopt orphans, as process 1 does. The script goes
// on once the launcher has collected one, whose exit code must not count.
func TestTerminalOrphan(t *testing.T) {
	t.Parallel()

	const script = `orphan=$(exit 99 >/dev/null & echo $!)
while [ -e /proc/$orphan ]; do sleep 0.01; done; exit 7`

	//nolint:gosec // The test's own program.
	cmd := exec.CommandContext(t.Context(), self(t), "adopt "+launcher(),
		terminalRequest(t, "/bin/sh", "-c", script))
	cmd.Env = []string{"PATH=/usr/bin:/bin", probeEnv + "=1"}
	start(t, cmd).wantEnd(7, "")
}

func TestTerminalSignals(t *testing.T) {
	t.Parallel()

	for name, number := range map[string]syscall.Signal{
		"HUP": unix.SIGHUP, "INT": unix.SIGINT, "TERM": unix.SIGTERM, "WINCH": unix.SIGWINCH,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// Both the program and its child have to get the signal.
			program := shell(t, t, `trap 'echo program; exit 7' `+name+`
sh -c 'trap "echo child; exit" `+name+`; echo ready; while :; do sleep 0.1; done'; sleep 100`)
			program.expect("ready", patience)

			err := program.cmd.Process.Signal(number)
			if err != nil {
				t.Fatal(err)
			}

			program.wantEnd(7, "child\nprogram\n")
		})
	}

	t.Run("closed terminal", func(t *testing.T) {
		t.Parallel()

		program := shell(t, t, "trap 'exit 7' HUP; echo ready; while :; do sleep 0.1; done")
		program.expect("ready", patience)
		_ = program.terminal.Close()
		_ = program.cmd.Wait()

		if code := program.cmd.ProcessState.ExitCode(); code != 7 {
			t.Errorf("exit code %d, want 7", code)
		}
	})
	t.Run("none ignored", func(t *testing.T) {
		t.Parallel()

		// A shell can't set a trap for a signal that it inherited as ignored.
		shell(t, t, "trap 'exit 7' TTOU; kill -TTOU $$; exit 1").wantEnd(7, "")
	})
	t.Run("early", func(t *testing.T) {
		t.Parallel()
		rapid.Check(t, func(test *rapid.T) { testEarlySignal(t, test) })
	})
}

// testEarlySignal sends a signal once the launcher has a child, which often
// isn't the command yet.
func testEarlySignal(t *testing.T, test *rapid.T) {
	t.Helper()

	number := rapid.SampledFrom([]syscall.Signal{unix.SIGHUP, unix.SIGINT, unix.SIGTERM}).
		Draw(test, "signal")
	pause := time.Duration(rapid.IntRange(0, 5000).Draw(test, "microseconds")) * time.Microsecond

	sleep := start(test, command(t, "/usr/bin:/bin", terminalRequest(t, "sleep", "100")))
	tasks := filepath.Join("/proc", strconv.Itoa(sleep.cmd.Process.Pid), "task/*/children")

	for limit := time.Now().Add(patience); ; {
		var children []byte

		files, _ := filepath.Glob(tasks)
		for _, file := range files {
			found, _ := os.ReadFile(file) //nolint:gosec // The kernel's file.
			children = append(children, found...)
		}

		if len(children) > 0 {
			break
		}

		if time.Now().After(limit) {
			test.Fatal("the launcher has no child")
		}
	}

	<-time.After(pause)

	err := sleep.cmd.Process.Signal(number)
	if err != nil {
		test.Fatal(err)
	}

	// The code would be -1 if the signal had ended the launcher itself.
	sleep.wantEnd(128+int(number), "")
}

func TestTerminalLandlock(t *testing.T) {
	t.Parallel()
	testRules(t, launch.RulesLaunch, true)
}
