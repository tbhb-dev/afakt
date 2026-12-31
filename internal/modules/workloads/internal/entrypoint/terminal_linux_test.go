// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package entrypoint_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/entrypoint"
)

// These tests need a real terminal and real processes, so they wait in real
// time, with a deadline for each wait.
const (
	patience = 20 * time.Second

	ctrlC, ctrlZ = "\x03", "\x1a"
)

// session is a launcher whose input and output are a terminal of its own.
type session struct {
	rapid.TB

	cmd      *exec.Cmd
	terminal *os.File
	output   string
}

// onTerminal is a launcher that stays as the parent of its command.
func onTerminal(t *testing.T, args ...string) *exec.Cmd {
	t.Helper()

	return command(t, "/usr/bin:/bin",
		encode(t, entrypoint.Request{Dir: "/", Command: args, Landlock: nil, Terminal: true}))
}

func start(test rapid.TB, cmd *exec.Cmd) *session {
	test.Helper()

	terminal, err := pty.Start(cmd)
	// Only then does a read keep to its deadline.
	err = errors.Join(err, unix.SetNonblock(int(terminal.Fd()), true))
	if err != nil {
		test.Fatal(err)
	}

	return &session{TB: test, cmd: cmd, terminal: terminal, output: ""}
}

// shell runs a script as the command.
func shell(t *testing.T, test rapid.TB, script string) *session {
	t.Helper()

	return start(test, onTerminal(t, "/bin/sh", "-c", script))
}

// read adds to the output until it has text, or until the terminal closes.
func (s *session) read(text string, limit time.Duration) bool {
	s.Helper()

	// This fails if the test closed the terminal, and so does the read.
	_ = s.terminal.SetReadDeadline(time.Now().Add(limit))
	buffer := make([]byte, 4096)

	for text == "" || !strings.Contains(s.output, text) {
		count, err := s.terminal.Read(buffer)
		s.output += strings.ReplaceAll(string(buffer[:count]), "\r", "")

		if errors.Is(err, os.ErrDeadlineExceeded) {
			s.Fatalf("no %q within %s after %q", text, limit, s.output)
		}

		if err != nil {
			return false
		}
	}

	return true
}

// say sends keys and waits for text, whose output up to there it forgets. Keys
// that don't arrive show by the text that doesn't come.
func (s *session) say(keys, text string, limit time.Duration) {
	s.Helper()

	_, _ = s.terminal.WriteString(keys)

	if !s.read(text, limit) {
		s.Fatalf("the terminal closed after %q, before %q", s.output, text)
	}

	_, s.output, _ = strings.Cut(s.output, text)
}

// wantEnd waits for the launcher's exit code, which is -1 if a signal ended it.
func (s *session) wantEnd(code int, output string) {
	s.Helper()
	s.read("", patience)

	_ = s.cmd.Wait()
	_ = s.terminal.Close()

	if got := s.cmd.ProcessState.ExitCode(); got != code || !strings.Contains(s.output, output) {
		s.Errorf("exit code %d with %q, want %d with %q", got, s.output, code, output)
	}
}

func TestTerminalStop(t *testing.T) {
	t.Parallel()

	// Without the parent, a program that Ctrl+Z stopped would never get the INT.
	for name, keys := range map[string]string{"Ctrl+C": "C", "Ctrl+Z, then Ctrl+C": "ZC"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			sleep := shell(t, t, "echo ready; exec sleep 100")
			sleep.say("", "ready", patience)

			for _, key := range keys {
				sleep.say(string(key-'@'), "^"+string(key), patience)
			}

			sleep.wantEnd(130, "")
		})
	}

	t.Run("stops itself", func(t *testing.T) {
		t.Parallel()

		program := shell(t, t, `trap 'echo resumed; exit 7' CONT; echo ready; kill -STOP $$
while :; do sleep 0.1; done`)
		program.say("", "ready", patience)
		program.say("", "resumed", time.Second)
		program.wantEnd(7, "")
	})
	t.Run("whole group", func(t *testing.T) {
		t.Parallel()

		// The shell waits for its child, which Ctrl+Z stops too.
		program := shell(t, t, `sh -c 'echo ready; read -r line; echo "got $line"'; exit 7`)
		program.say("", "ready", patience)
		program.say(ctrlZ, "^Z", patience)
		program.say("words\n", "got words", time.Second)
		program.wantEnd(7, "")
	})
	t.Run("job in a shell", func(t *testing.T) {
		t.Parallel()

		cmd := onTerminal(t, "/bin/sh", "-i")
		cmd.Env = append(cmd.Env, "PS1=prompt>")
		jobs := start(t, cmd)
		// The quotes keep the echo of the keys from looking like the output.
		jobs.say("sh -c 'echo rea\"\"dy; exec cat'\n", "ready", patience)
		jobs.say(ctrlZ, "Stopped", patience)
		jobs.say("", "prompt>", patience)
		jobs.say("fg\n", "exec cat", patience) // The shell names the job.
		jobs.say("words\n", "words", patience) // The echo.
		jobs.say("", "words", patience)        // From cat.
		jobs.say(ctrlC, "prompt>", patience)
		jobs.say("exit 5\n", "exit 5", patience)
		jobs.wantEnd(5, "")
	})
}

// The probe gives the terminal to a child that ends, and stops itself.
func TestTerminalForeground(t *testing.T) {
	t.Parallel()

	cmd := onTerminal(t, self(), "lend", "foreground", "stop", "foreground")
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
				// Each of these ends a program that doesn't handle it.
				number := rapid.IntRange(int(unix.SIGHUP), int(unix.SIGTERM)).Draw(test, "signal")
				code, script = 128+number, "kill -"+strconv.Itoa(number)+" $$"
			}

			ended := shell(t, test, script)
			ended.wantEnd(code, "")

			if ended.output != "" {
				test.Errorf("output %q, want none", ended.output)
			}
		})
	})

	for program, code := range map[string]int{"/missing": 127, "/etc/passwd": 126} {
		t.Run(program, func(t *testing.T) {
			t.Parallel()
			start(t, onTerminal(t, program)).wantEnd(code, "afakt-entrypoint: ")
		})
	}

	t.Run("no terminal", func(t *testing.T) {
		t.Parallel()

		code, _, stderr := run(t, onTerminal(t, "sh", "-c", "exit 7"))
		if code != 125 || !strings.Contains(stderr, "on the terminal") {
			t.Errorf("exit code %d with %q, want 125", code, stderr)
		}
	})
}

// The probe has the launcher adopt orphans, as process 1 does. The script goes
// on once the launcher has collected one, whose exit code must not count.
// Without the files of its runtime, the launcher would fail during the sleep.
func TestTerminalOrphan(t *testing.T) {
	t.Parallel()

	const script = `orphan=$(exit 99 >/dev/null & echo $!)
while [ -e /proc/$orphan ]; do sleep 0.01; done; sleep 0.2; exit 7`

	cmd := onTerminal(t, "/bin/sh", "-c", script)
	cmd.Path, cmd.Args = self(), append([]string{"", "adopt"}, cmd.Args...)
	cmd.Env = append(cmd.Env, probeEnv+"=1")
	start(t, cmd).wantEnd(7, "")
}

func TestTerminalSignals(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"HUP", "INT", "TERM", "WINCH"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// Both the program and its child have to get the signal.
			program := shell(t, t, `trap 'echo program; exit 7' `+name+`
sh -c 'trap "echo child; exit" `+name+`; echo ready; while :; do sleep 0.1; done'; sleep 100`)
			program.say("", "ready", patience)

			_ = program.cmd.Process.Signal(unix.SignalNum("SIG" + name))
			program.wantEnd(7, "child\nprogram\n")
		})
	}

	t.Run("closed terminal", func(t *testing.T) {
		t.Parallel()

		program := shell(t, t, "trap 'exit 7' HUP; echo ready; while :; do sleep 0.1; done")
		program.say("", "ready", patience)
		_ = program.terminal.Close()
		program.wantEnd(7, "")
	})
	t.Run("none ignored", func(t *testing.T) {
		t.Parallel()

		// A shell can't set a trap for a signal that it inherited as ignored.
		shell(t, t, "trap 'exit 7' TTOU; kill -TTOU $$; exit 1").wantEnd(7, "")
	})
}

// The child may not be the command yet when the signal comes. The launcher can't
// pass on a KILL, and it isn't process 1 here, whose end the kernel lets nobody
// survive. The terminal only closes once the child has ended too, so wantEnd
// fails if that stays. A failure ends the test without shrinking, which would
// wait again for each try.
func TestTerminalAnyMoment(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(test *rapid.T) {
		signals := []syscall.Signal{unix.SIGHUP, unix.SIGINT, unix.SIGTERM, unix.SIGKILL}
		number := rapid.SampledFrom(signals).Draw(test, "signal")
		pause := rapid.IntRange(0, int(5*time.Millisecond)).Draw(test, "pause")
		script, code := "echo ready; exec sleep 100", 128+int(number)

		if number == unix.SIGKILL {
			// The kernel sends the command a HUP, which not every program ends by.
			script, code = "trap '' HUP; "+script, -1
		}

		sleep := shell(t, t, script)

		var pid []byte // The child's, in text.
		for limit := time.Now().Add(patience); len(pid) == 0 && time.Now().Before(limit); {
			pid, _ = os.ReadFile(fmt.Sprintf("/proc/%d/task/%[1]d/children", sleep.cmd.Process.Pid))
		}

		if rapid.Bool().Draw(test, "command runs") {
			sleep.say("", "ready", patience)
		}

		<-time.After(time.Duration(pause))

		err := sleep.cmd.Process.Signal(number)
		if err != nil || len(pid) == 0 {
			t.Fatalf("the first thread has the child %q: %v", pid, err)
		}

		sleep.wantEnd(code, "")
	})
}

// Without Landlock, the command can read what the launcher has open.
func TestTerminalFiles(t *testing.T) {
	t.Parallel()

	file, _ := os.Open(self())
	cmd := onTerminal(t, "sh", "-c", "ls -l /proc/$PPID/fd")
	cmd.ExtraFiles = []*os.File{file, file}
	files := start(t, cmd)
	files.wantEnd(0, " 2 -> /dev/")

	if strings.Contains(files.output, file.Name()) {
		t.Errorf("an inherited file is open:\n%s", files.output)
	}
}

func TestTerminalLandlock(t *testing.T) {
	t.Parallel()
	testRules(t, entrypoint.RulesLaunch, true)
}
