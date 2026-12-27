// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux || darwin

package terminaltool_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/term"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/terminaltool"
)

const (
	childArg        = "terminaltool-child"
	probeEnv        = "AFAKT_TERMINALTOOL_TEST"
	interrupt       = "interrupt"
	terminate       = "terminate"
	ignore          = "ignore"
	stopSelf        = "stop"
	stopIgnore      = "stop-ignore"
	runnerMode      = "runner"
	dirtyDisplay    = "\x1b[>1u\x1b[?25l"
	repairedDisplay = "\x1b[<u\x1b[>4m\x1b[?25h"
	sameTTY         = "same tty"
)

var (
	_       error = syscall.Errno(0)
	_       error = (*exec.ExitError)(nil)
	errStop       = errors.New("terminal tool test cancelled")
)

//coverage:ignore TestMain dispatches to the helper only in the child process.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == childArg {
		os.Exit(child(os.Args[2], os.Args[3], os.Args[4:]...))
	}

	os.Exit(m.Run())
}

//coverage:ignore Only the child changes terminal modes and handles signals.
func child(mode, group string, extra ...string) int {
	if mode == runnerMode {
		return runInHelper(extra...)
	}

	if strconv.Itoa(syscall.Getpgrp()) != group {
		return 98
	}

	if display, ok := strings.CutPrefix(mode, "display:"); ok {
		return displayChild(display)
	}

	switch mode {
	case interrupt:
		signal.Reset(os.Interrupt)

		_ = syscall.Kill(os.Getpid(), syscall.SIGINT)

		<-time.After(5 * time.Second)
	case terminate, ignore, stopIgnore:
		return waitForTermination(mode)
	case stopSelf:
		return runStopSelf(extra)
	default:
		for _, file := range []*os.File{os.Stdin, os.Stdout, os.Stderr} {
			if !term.IsTerminal(int(file.Fd())) {
				return 97
			}
		}

		_, _ = fmt.Fprintln(os.Stdout, os.Getenv(probeEnv))
		_, _ = fmt.Fprintln(os.Stderr, "from stderr")
		status, _ := strconv.Atoi(mode)

		return status
	}

	return 96
}

//coverage:ignore Only the helper runner executes inside a disposable process group.
func runInHelper(extra ...string) int {
	path, err := os.Executable()
	if err != nil || len(extra) < 1 {
		return 93
	}

	in, out := os.NewFile(3, "in"), os.NewFile(4, "out")

	args := append([]string{childArg, extra[0], strconv.Itoa(syscall.Getpgrp())}, extra[1:]...)

	status, err := terminaltool.Run(context.Background(), in, out, path, args...)
	if err != nil {
		return 92
	}

	return status
}

//coverage:ignore Only the child changes terminal modes and stops itself.
func runStopSelf(extra []string) int {
	if len(extra) < 4 {
		return 93
	}

	sig := syscall.SIGSTOP
	if extra[0] == "tstp" {
		sig = syscall.SIGTSTP
		signal.Reset(syscall.SIGTSTP)
	}

	count, _ := strconv.Atoi(extra[1])
	code, _ := strconv.Atoi(extra[2])
	beforeGroup, rawFD := syscall.Getpgrp(), int(os.Stdin.Fd())

	_, err := term.MakeRaw(rawFD)
	if err != nil {
		return 95
	}

	rawState, err := term.GetState(rawFD)
	if err != nil {
		return 91
	}

	for range count {
		_ = syscall.Kill(os.Getpid(), sig)
	}

	afterState, err := term.GetState(rawFD)
	if err != nil || !reflect.DeepEqual(afterState, rawState) || syscall.Getpgrp() != beforeGroup {
		return 90
	}

	_, _ = fmt.Fprintf(os.Stdout, "ok %s\n", extra[3])

	return code
}

//coverage:ignore The stand-in runs in a re-executed test binary.
func displayChild(mode string) int {
	if mode == ignore {
		signal.Ignore(syscall.SIGTERM)
	}

	_, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return 95
	}

	_, _ = os.Stdout.WriteString(dirtyDisplay + "!")

	switch mode {
	case "direct", ignore:
		var input [1]byte

		_, err := io.ReadFull(os.Stdin, input[:])
		if err != nil {
			return 94
		}

		_, _ = os.Stderr.Write(input[:])

		if mode == ignore {
			<-time.After(15 * time.Second)

			return 93
		}
	case "kill":
	default:
		status, _ := strconv.Atoi(mode)

		return status
	}

	_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)

	// The signal can take a moment to arrive.
	<-time.After(time.Minute)

	return 92
}

//coverage:ignore The parent test must keep its own signal handling and terminal state.
func waitForTermination(mode string) int {
	signals := make(chan os.Signal, 1)

	if mode == ignore || mode == stopIgnore {
		signal.Ignore(syscall.SIGTERM)
	} else {
		signal.Notify(signals, syscall.SIGTERM)
		defer signal.Stop(signals)
	}

	_, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		return 95
	}

	if mode == stopIgnore {
		_ = syscall.Kill(os.Getpid(), syscall.SIGSTOP)
	}

	_, _ = fmt.Fprintln(os.Stdout, "ready")

	select {
	case <-signals:
		_, _ = fmt.Fprintln(os.Stdout, "received SIGTERM")

		return 0
	case <-time.After(15 * time.Second):
		return 94
	}
}

func TestRunStatusAndStreams(t *testing.T) {
	t.Setenv(probeEnv, "from stdout")

	for mode, want := range map[string]int{"0": 0, "1": 1, "130": 130, interrupt: 130} {
		_, terminal := openTerminal(t)
		output, out := openTerminal(t)

		code, err := runChild(t.Context(), terminal, out, mode)
		if code != want || err != nil {
			t.Fatalf("Run in mode %q = (%d, %v), want (%d, nil)", mode, code, err, want)
		}

		if mode != interrupt {
			// out stays open until here, because macOS drops unread output when it closes.
			lines := bufio.NewReader(output)
			assertLine(t, lines, "from stdout")
			assertLine(t, lines, "from stderr")
			check(t, out.Close())
		}
	}
}

func TestRunCancellation(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{terminate, ignore, stopIgnore} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			_, terminal := openTerminal(t)
			terminalFD := int(terminal.Fd())
			before, err := term.GetState(terminalFD)
			check(t, err)

			output, out, err := os.Pipe()
			check(t, err)
			t.Cleanup(func() { _ = output.Close(); _ = out.Close() })
			check(t, output.SetReadDeadline(time.Now().Add(10*time.Second)))

			ctx, cancel := context.WithCancelCause(t.Context())
			done := make(chan struct{})

			var runErr error

			t.Cleanup(func() { cancel(errStop); <-done })

			go func() {
				defer close(done)

				_, runErr = runChild(ctx, terminal, out, mode)
			}()

			lines := bufio.NewReader(output)
			assertLine(t, lines, "ready")

			assertTerminalMode(t, terminalFD, before, true)

			started := time.Now()

			cancel(errStop)
			<-done
			checkCancellation(t, mode, time.Since(started), runErr, lines)
			assertTerminalMode(t, terminalFD, before, false)
		})
	}
}

func TestRunStopped(t *testing.T) {
	// Skip tsan's 1s exit sleep in child helpers so rapid covers many cases.
	t.Setenv("GORACE", strings.TrimSpace(os.Getenv("GORACE")+" atexit_sleep_ms=0"))
	rapid.Check(t, func(run *rapid.T) {
		kind := rapid.SampledFrom([]string{stopSelf, "tstp"}).Draw(run, "signal")
		count := rapid.IntRange(1, 3).Draw(run, "stops")
		wantCode := rapid.IntRange(0, 80).Draw(run, "exit")
		payload := rapid.StringMatching(`[a-z0-9]{1,8}`).Draw(run, "payload")

		master, terminal := openTerminal(run)
		terminalFD := int(terminal.Fd())
		before, err := term.GetState(terminalFD)
		check(run, err)

		args := []string{kind, strconv.Itoa(count), strconv.Itoa(wantCode), payload}
		ctx, cancel := context.WithTimeout(run.Context(), 2*time.Second)

		defer cancel()

		var code int

		if kind == stopSelf {
			code, err = runChild(ctx, terminal, terminal, stopSelf, args...)
		} else {
			cmd := startHelperGroup(ctx, run, terminal, terminal, stopSelf, args...)
			err = cmd.Wait()

			if exit, ok := errors.AsType[*exec.ExitError](err); ok {
				code, err = exit.ExitCode(), nil
			}
		}

		if code != wantCode || err != nil {
			run.Fatalf("%s x%d = (%d, %v), want (%d, nil)", kind, count, code, err, wantCode)
		}

		assertDisplayEnd(run, bufio.NewReader(master), terminal, "ok "+payload+"\n")
		assertTerminalMode(run, terminalFD, before, false)
	})
}

func TestRunStartErrors(t *testing.T) {
	t.Parallel()

	master, terminal := openTerminal(t)
	screen := bufio.NewReader(master)

	for path, want := range map[string]error{
		"relative":                 os.ErrInvalid,
		t.TempDir() + "/not-found": os.ErrNotExist,
	} {
		_, err := terminaltool.Run(t.Context(), terminal, terminal, path)
		if !errors.Is(err, want) {
			t.Errorf("Run(%q) error = %v, want %v", path, err, want)
		}

		assertDisplayEnd(t, screen, terminal, "")
	}
}

func TestRunKilledDisplay(t *testing.T) {
	t.Parallel()

	t.Run("direct", func(t *testing.T) {
		t.Parallel()

		rapid.Check(t, func(run *rapid.T) {
			input := rapid.Byte().Draw(run, "input")
			checkKilledDisplay(run, "direct", input, 2*time.Second)
		})
	})
	t.Run("forced", func(t *testing.T) {
		t.Parallel()

		checkKilledDisplay(t, ignore, '\x03', 10*time.Second)
	})
}

func checkKilledDisplay(test terminalTest, mode string, input byte, limit time.Duration) {
	test.Helper()
	master, terminal := openTerminal(test)
	screen := bufio.NewReader(master)
	terminalFD := int(terminal.Fd())
	before, err := term.GetState(terminalFD)
	check(test, err)

	ctx, cancel := context.WithCancelCause(test.Context())
	done := make(chan struct{})

	var (
		code   int
		runErr error
	)

	test.Cleanup(func() { cancel(errStop); <-done })

	go func() {
		defer close(done)

		code, runErr = runChild(ctx, terminal, terminal, "display:"+mode)
	}()

	assertDisplay(test, screen, terminal, dirtyDisplay+"!")
	assertTerminalMode(test, terminalFD, before, true)

	started := time.Now()
	_, err = master.Write([]byte{input})
	check(test, err)
	assertDisplay(test, screen, terminal, string([]byte{input}))

	if mode == ignore {
		assertDisplayEnd(test, screen, terminal, "")

		started = time.Now()

		cancel(errStop)
	}

	select {
	case <-done:
	case <-time.After(time.Until(started.Add(limit))):
		test.Fatalf("Run did not return within %v", limit)
	}

	if mode == ignore {
		if code != 0 || !errors.Is(runErr, errStop) || time.Since(started) < 5*time.Second {
			test.Fatalf(
				"forced cancellation returned (%d, %v) after %v",
				code,
				runErr,
				time.Since(started),
			)
		}
	} else if code != -1 || runErr != nil {
		test.Fatalf("direct kill returned (%d, %v), want (-1, nil)", code, runErr)
	}

	assertDisplayEnd(test, screen, terminal, repairedDisplay)
	assertTerminalMode(test, terminalFD, before, false)
}

func TestRunDisplayExit(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(run *rapid.T) {
		status := rapid.OneOf(
			rapid.SampledFrom([]int{0, 130, 137}), rapid.IntRange(1, 255),
		).Draw(run, "status")
		master, terminal := openTerminal(run)

		code, err := runChild(run.Context(), terminal, terminal, "display:"+strconv.Itoa(status))
		if code != status || err != nil {
			run.Fatalf("Run returned (%d, %v), want (%d, nil)", code, err, status)
		}

		assertDisplayEnd(run, bufio.NewReader(master), terminal, dirtyDisplay+"!")
	})
}

func TestRestoreDisplay(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rapid.Check(t, func(run *rapid.T) {
		destinations := rapid.SampledFrom([]string{sameTTY, "other tty", "nil", "file", "pipe"})
		destination := destinations.Draw(run, "destination")
		master, terminal := openTerminal(run)
		out, checkOutput := displayDestination(run, dir, destination, terminal)

		code, err := runChild(run.Context(), terminal, out, "display:kill")
		if code != -1 || err != nil {
			run.Fatalf("Run returned (%d, %v), want (-1, nil)", code, err)
		}

		want := ""
		if destination == sameTTY {
			want = dirtyDisplay + "!" + repairedDisplay
		}

		checkOutput()
		assertDisplayEnd(run, bufio.NewReader(master), terminal, want)
	})
}

func displayDestination(
	run *rapid.T,
	dir, destination string,
	terminal *os.File,
) (*os.File, func()) {
	const childOutput = dirtyDisplay + "!"

	switch destination {
	case sameTTY:
		out, err := os.OpenFile(terminal.Name(), os.O_WRONLY|syscall.O_NOCTTY, 0)
		check(run, err)
		run.Cleanup(func() { _ = out.Close() })

		return out, func() {}
	case "other tty":
		master, out := openTerminal(run)

		return out, func() { assertDisplayEnd(run, bufio.NewReader(master), out, childOutput) }
	case "nil":
		return nil, func() {}
	case "file":
		out, err := os.CreateTemp(dir, "output-")
		check(run, err)
		run.Cleanup(func() { _ = out.Close() })

		return out, func() {
			_, err := out.Seek(0, io.SeekStart)
			check(run, err)
			assertOutput(run, out, childOutput)
		}
	default:
		reader, out, err := os.Pipe()
		check(run, err)
		run.Cleanup(func() { _ = reader.Close(); _ = out.Close() })

		return out, func() {
			check(run, out.Close())
			assertOutput(run, reader, childOutput)
		}
	}
}

func TestRestoreDisplayError(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(run *rapid.T) {
		_, terminal := openTerminal(run)
		status := rapid.SampledFrom([]int{130, -1}).Draw(run, "signal status")
		mode := interrupt

		if status == -1 {
			mode = "display:kill"
		}

		readOnly, err := os.OpenFile(terminal.Name(), os.O_RDONLY|syscall.O_NOCTTY, 0)
		check(run, err)
		run.Cleanup(func() { _ = readOnly.Close() })

		terminalFD := int(terminal.Fd())
		before, err := term.GetState(terminalFD)
		check(run, err)

		code, err := runChild(run.Context(), terminal, readOnly, mode)
		if code != status || !errors.Is(err, syscall.EBADF) ||
			!strings.Contains(err.Error(), "restore terminal display") {
			run.Fatalf("Run = (%d, %v), want status %d and display write error", code, err, status)
		}

		assertTerminalMode(run, terminalFD, before, false)
	})
}

func assertTerminalMode(test terminalTest, terminalFD int, before *term.State, wantChanged bool) {
	test.Helper()

	state, err := term.GetState(terminalFD)
	check(test, err)

	if changed := !reflect.DeepEqual(state, before); changed != wantChanged {
		test.Fatalf("terminal settings changed = %t, want %t", changed, wantChanged)
	}
}

func assertOutput(test terminalTest, reader io.Reader, want string) {
	test.Helper()

	got, err := io.ReadAll(reader)
	check(test, err)

	if string(got) != want {
		test.Fatalf("output %q, want %q", got, want)
	}
}

func assertDisplayEnd(test terminalTest, screen *bufio.Reader, terminal *os.File, want string) {
	test.Helper()
	// Keep the slave open until the read. The marker exposes any extra output.
	const end = "\x00"

	_, err := terminal.WriteString(end)
	check(test, err)
	assertDisplay(test, screen, terminal, want+end)
}

func assertDisplay(test terminalTest, screen *bufio.Reader, terminal *os.File, want string) {
	test.Helper()
	// macOS PTY masters do not support Go read deadlines.
	timeout := time.AfterFunc(2*time.Second, func() { _ = terminal.Close() })
	defer timeout.Stop()

	got, err := screen.ReadString(want[len(want)-1])
	if err != nil || got != want {
		test.Fatalf("terminal output (%q, %v), want %q", got, err, want)
	}
}

func checkCancellation(
	t *testing.T,
	mode string,
	elapsed time.Duration,
	err error,
	lines *bufio.Reader,
) {
	t.Helper()

	if !errors.Is(err, errStop) {
		t.Fatalf("Run error = %v, want %v", err, errStop)
	}

	if mode == terminate {
		assertLine(t, lines, "received SIGTERM")
	} else if elapsed < 5*time.Second || elapsed > 10*time.Second {
		t.Errorf("forceful termination took %v, want about 5s", elapsed)
	}
}

func runChild(
	ctx context.Context,
	terminal, out *os.File,
	mode string,
	extra ...string,
) (int, error) {
	path, err := os.Executable()
	if err != nil {
		return 0, fmt.Errorf("find test binary: %w", err)
	}

	args := append([]string{childArg, mode, strconv.Itoa(syscall.Getpgrp())}, extra...)

	status, err := terminaltool.Run(ctx, terminal, out, path, args...)
	if err != nil {
		return status, fmt.Errorf("run test child: %w", err)
	}

	return status, nil
}

func startHelperGroup(
	ctx context.Context,
	test terminalTest,
	terminal, out *os.File,
	mode string,
	extra ...string,
) *exec.Cmd {
	test.Helper()

	path, err := os.Executable()
	check(test, err)

	sys := new(syscall.SysProcAttr)
	sys.Setpgid = true

	args := append([]string{childArg, runnerMode, "0", mode}, extra...)
	//nolint:gosec // Re-runs the test binary in a disposable process group.
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.SysProcAttr, cmd.ExtraFiles = sys, []*os.File{terminal, out}
	check(test, cmd.Start())

	return cmd
}

type terminalTest interface {
	rapid.TB

	Cleanup(cleanup func())
	Context() context.Context
}

func openTerminal(t terminalTest) (*os.File, *os.File) {
	t.Helper()

	master, slave, err := pty.Open()
	check(t, err)
	t.Cleanup(func() { _ = master.Close(); _ = slave.Close() })

	return master, slave
}

func assertLine(t *testing.T, lines *bufio.Reader, want string) {
	t.Helper()

	line, err := lines.ReadString('\n')
	if err != nil || strings.TrimRight(line, "\r\n") != want {
		t.Fatalf("read (%q, %v), want line %q", line, err, want)
	}
}

func check(t terminalTest, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
