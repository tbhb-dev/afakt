// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Exercise the terminal lifecycle with a fake guest.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
)

type shellGuest struct {
	port.Guest

	start func(context.Context, workload.Command, io.Writer) (port.Process, error)
}

//nolint:ireturn // Guest.Start returns the process port.
func (g shellGuest) Start(
	ctx context.Context,
	cmd workload.Command,
	stdout, _ io.Writer,
) (port.Process, error) {
	return g.start(ctx, cmd, stdout)
}

type shellProcess struct {
	port.Process

	stdin    io.WriteCloser
	wait     func() (workload.Exit, error)
	killable bool
	resize   func(workload.TerminalSize) error //exhaustruct:optional
}

func (p shellProcess) Resize(size workload.TerminalSize) error {
	if p.resize == nil {
		return nil
	}

	return p.resize(size)
}

func (p shellProcess) Stdin() io.WriteCloser        { return p.stdin }
func (p shellProcess) Wait() (workload.Exit, error) { return p.wait() }

// If Signal can't kill the shell, whoever tries has to say that it may go on.
func (p shellProcess) Signal(signal workload.Signal) error {
	if signal == workload.Kill && !p.killable {
		return io.ErrClosedPipe
	}

	return nil
}

const (
	normalExit = "exit"
	xterm      = "xterm"
	canceled   = "canceled"
	killed     = "killed"
)

func TestShellRestoresTerminal(t *testing.T) {
	t.Parallel()

	for _, scenario := range []string{
		normalExit, "start error", "VM stopped", "supervisor disconnected", canceled, killed,
	} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()

			checkShell(t, scenario)
		})
	}
}

func checkShell(t *testing.T, scenario string) {
	t.Helper()

	master, slave := openShellPTY(t)
	terminalFD := int(slave.Fd())

	before, err := term.GetState(terminalFD)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	guest := shellGuest{
		Guest: nil,
		start: func(ctx context.Context, cmd workload.Command, stdout io.Writer) (port.Process, error) {
			checkShellCommand(t, terminalFD, before, cmd)

			if scenario == "start error" {
				return nil, io.ErrUnexpectedEOF
			}

			reader, writer := io.Pipe()
			stop := context.AfterFunc(ctx, func() { _ = reader.Close() })

			t.Cleanup(func() { stop(); _ = reader.Close(); _ = writer.Close() })

			return shellProcess{
				Process:  nil,
				stdin:    writer,
				killable: scenario == killed,
				wait: func() (workload.Exit, error) {
					checkRaw(t, terminalFD, before)

					switch scenario {
					case normalExit:
						return checkInput(t, master, reader, stdout)
					case canceled, killed:
						cancel()
						<-ctx.Done()

						if scenario == canceled {
							return workload.Exit{}, ctx.Err()
						}
					}

					return workload.Exit{}, io.ErrUnexpectedEOF // The error of a cut stream says nothing about the cause.
				},
			}, nil
		},
	}

	var stdout strings.Builder

	code, err := interact(ctx, guest, xterm, slave, &stdout, io.Discard, nil)
	checkShellResult(t, scenario, code, err, stdout.String())

	after, stateErr := term.GetState(terminalFD)
	if stateErr != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("terminal was not restored: %v", stateErr)
	}
}

func checkInput(
	t *testing.T,
	master io.StringWriter,
	reader io.Reader,
	stdout io.Writer,
) (workload.Exit, error) {
	t.Helper()

	const keys = "\x03\x04\x1aecho hi\nexit 3\n"

	_, err := master.WriteString(keys)
	if err != nil {
		t.Fatal(err)
	}

	data := make([]byte, len(keys))

	_, err = io.ReadFull(reader, data)
	if err != nil || string(data) != keys {
		t.Fatalf("guest input %q: %v", data, err)
	}

	_, _ = io.WriteString(stdout, "hi\r\n")

	return workload.Exit{Code: 3}, nil
}

func checkRaw(t *testing.T, terminalFD int, before *term.State) {
	t.Helper()

	raw, err := term.GetState(terminalFD)
	if err != nil || reflect.DeepEqual(raw, before) {
		t.Errorf("terminal did not enter raw mode: %v", err)
	}
}

// Until the shell runs, the terminal turns Ctrl-C into a signal.
func checkShellCommand(t *testing.T, terminalFD int, before *term.State, cmd workload.Command) {
	t.Helper()

	state, err := term.GetState(terminalFD)
	if err != nil || !reflect.DeepEqual(state, before) {
		t.Errorf("terminal changed before the shell ran: %v", err)
	}

	if !cmd.TTY || len(cmd.Env) != 0 || !slices.Equal(cmd.Args[4:], []string{xterm}) ||
		cmd.Size == nil || *cmd.Size != (workload.TerminalSize{Rows: 32, Columns: 100}) {
		t.Errorf("shell command: %+v", cmd)
	}
}

func checkShellResult(t *testing.T, scenario string, code int, err error, output string) {
	t.Helper()

	if scenario == normalExit && (code != 3 || err != nil || output != "hi\r\n") ||
		scenario != normalExit && err == nil {
		t.Fatalf("shell status %d, error %v, output %q", code, err, output)
	}

	// This gives the exit status of an interrupted command.
	if (scenario == canceled || scenario == killed) != errors.Is(err, context.Canceled) {
		t.Errorf("%s has the wrong exit status: %v", scenario, err)
	}

	// Nobody can reach a shell anymore whose afakt was told to end.
	if (scenario == canceled) != strings.Contains(fmt.Sprint(err), stillRunning) {
		t.Errorf("%s: %v", scenario, err)
	}
}

func TestShellInterruptedDuringStart(t *testing.T) {
	t.Parallel()

	_, slave := openShellPTY(t)

	before, err := term.GetState(int(slave.Fd()))
	if err != nil {
		t.Fatal(err)
	}

	guest, signals := newWaitingGuest(), make(chan os.Signal)

	go func() {
		<-guest.starting

		signals <- os.Interrupt
	}()

	_, err = interact(t.Context(), guest, xterm, slave, io.Discard, io.Discard, signals)
	if !errors.Is(err, context.Canceled) || err.Error() != maybeStarted {
		t.Fatalf("error %v", err)
	}

	<-guest.ended

	after, err := term.GetState(int(slave.Fd()))
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("terminal changed: %v", err)
	}
}

// A terminal that goes away during the start must not leave the shell running.
func TestShellKilledWithoutTerminal(t *testing.T) {
	t.Parallel()

	_, slave := openShellPTY(t)
	recording, _ := newExecGuest(t)

	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = null.Close() }()

	guest := shellGuest{
		Guest: nil,
		start: func(ctx context.Context, _ workload.Command, stdout io.Writer) (port.Process, error) {
			// The descriptor stays open, but isn't a terminal anymore.
			err := unix.Dup2(int(null.Fd()), int(slave.Fd()))
			if err != nil {
				return nil, errors.Join(err)
			}

			var command workload.Command

			command.Args = []string{"sleep", "30"}

			return recording.Start(ctx, command, stdout, io.Discard)
		},
	}

	_, err = interact(t.Context(), guest, xterm, slave, io.Discard, io.Discard, nil)
	if err == nil || <-recording.sent != workload.Kill {
		t.Fatalf("error %v", err)
	}
}

func openShellPTY(t *testing.T) (*os.File, *os.File) {
	t.Helper()

	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = master.Close(); _ = slave.Close() })

	err = pty.Setsize(slave, &pty.Winsize{Rows: 32, Cols: 100, X: 0, Y: 0})
	if err != nil {
		t.Fatal(err)
	}

	return master, slave
}

// The output of a run with -t reaches stdout, and none of it reaches stderr.
// The stand-in writes only to the writer that attend hands it. A PTY as the
// input makes attend take the path of an interactive run.
func TestRunTerminalOutput(t *testing.T) {
	t.Parallel()

	const output = "hi\r\n"

	_, slave := openShellPTY(t)
	proc, _, input := newStandIn()

	t.Cleanup(func() { _ = input.Close(); _ = proc.stdin.Close() })

	// Both run on another goroutine, so they report without ending the test.
	proc.follow = func(size *workload.TerminalSize, dest io.Writer) error {
		if size == nil || *size != (workload.TerminalSize{Rows: 32, Columns: 100}) {
			t.Errorf("the program starts with the size %v", size)
		}

		if dest == nil {
			t.Error("the program's output has no destination")

			return io.ErrClosedPipe
		}

		count, err := io.WriteString(dest, output)
		if count != len(output) {
			t.Errorf("wrote %d of %d bytes", count, len(output))
		}

		return errors.Join(err)
	}
	proc.wait = func() (workload.Exit, error) { return workload.Exit{Code: 3}, nil }

	var stdout, stderr strings.Builder

	code, _, err := attend(t.Context(), proc, true, slave, &stdout, &stderr, nil)
	if code != 3 || err != nil || stdout.String() != output || stderr.Len() != 0 {
		t.Fatalf("status %d, error %v, stdout %q, stderr %q",
			code, err, stdout.String(), stderr.String())
	}
}

// The wait returns only after the failed write has canceled the shell, which is
// the order of a write that races the shell's exit.
func TestShellKeepsStatusAfterInputError(t *testing.T) {
	t.Parallel()

	master, slave := openShellPTY(t)
	guest := shellGuest{
		Guest: nil,
		start: func(ctx context.Context, _ workload.Command, _ io.Writer) (port.Process, error) {
			reader, writer := io.Pipe()
			_ = reader.Close()

			return shellProcess{
				Process:  nil,
				stdin:    writer,
				killable: false,
				wait: func() (workload.Exit, error) {
					_, err := master.WriteString("late\n")
					if err != nil {
						return workload.Exit{}, errors.Join(err)
					}

					<-ctx.Done()

					return workload.Exit{Code: 3}, nil
				},
			}, nil
		},
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	code, err := interact(ctx, guest, xterm, slave, io.Discard, io.Discard, nil)
	if code != 3 || err != nil || ctx.Err() != nil {
		t.Fatalf("shell status %d, error %v, context %v", code, err, ctx.Err())
	}
}

func TestShellRestoresTerminalAfterPanic(t *testing.T) {
	t.Parallel()

	_, slave := openShellPTY(t)
	terminalFD := int(slave.Fd())

	before, err := term.GetState(terminalFD)
	if err != nil {
		t.Fatal(err)
	}

	guest := shellGuest{
		Guest: nil,
		start: func(_ context.Context, cmd workload.Command, _ io.Writer) (port.Process, error) {
			checkShellCommand(t, terminalFD, before, cmd)

			_, writer := io.Pipe()

			return shellProcess{
				Process:  nil,
				stdin:    writer,
				killable: false,
				wait: func() (workload.Exit, error) {
					checkRaw(t, terminalFD, before)
					panic("wait")
				},
			}, nil
		},
	}

	var recovered any

	func() {
		defer func() { recovered = recover() }()

		_, _ = interact(t.Context(), guest, xterm, slave, io.Discard, io.Discard, nil)
	}()

	after, err := term.GetState(terminalFD)
	if recovered != "wait" || err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("panic %v, terminal was not restored: %v", recovered, err)
	}
}

// shellInput is the input of a shell that reads only once gate is closed, or never
// if it's nil. As with a real stream, ctx ends a write that waits.
type shellInput struct {
	io.WriteCloser

	ctx     context.Context //nolint:containedctx // It stands for the stream's end.
	entered chan struct{}   // Gets a value when the first write waits.
	gate    chan struct{}
	got     chan []byte //exhaustruct:optional
}

func (i shellInput) Write(data []byte) (int, error) {
	select {
	case i.entered <- struct{}{}:
	default:
	}

	select {
	case <-i.gate:
		i.got <- bytes.Clone(data)

		return len(data), nil
	case <-i.ctx.Done():
		return 0, io.ErrClosedPipe
	}
}

// killedShell is a shell whose kill answers as signal says.
type killedShell struct {
	shellProcess

	signal func() error
}

func (p killedShell) Signal(workload.Signal) error { return p.signal() }

// leaveShell runs a shell that takes no input, and returns what interact did. The
// terminal has to be the same afterward.
func leaveShell(
	t *testing.T, signal func() error,
	wait func(context.Context, *os.File, <-chan struct{}) (workload.Exit, error),
) (int, error) {
	t.Helper()

	master, slave := openShellPTY(t)
	terminalFD := int(slave.Fd())

	before, err := term.GetState(terminalFD)
	if err != nil {
		t.Fatal(err)
	}

	start := func(ctx context.Context, _ workload.Command, _ io.Writer) (port.Process, error) {
		input := shellInput{ctx: ctx, entered: make(chan struct{}, 1), gate: nil, WriteCloser: nil}

		return killedShell{
			signal: signal, Process: nil, stdin: input, killable: false,
			wait: func() (workload.Exit, error) { return wait(ctx, master, input.entered) },
		}, nil
	}

	// The real terminal rules out a synctest bubble.
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	guest := shellGuest{Guest: nil, start: start}
	code, err := interact(ctx, guest, xterm, slave, io.Discard, io.Discard, nil)

	after, stateErr := term.GetState(terminalFD)
	if stateErr != nil || !reflect.DeepEqual(before, after) || ctx.Err() != nil {
		t.Fatalf("terminal was not restored: %v, %v", stateErr, ctx.Err())
	}

	return code, err
}

// typeKeys sends each of the keys by itself.
func typeKeys(t *testing.T, master io.StringWriter, keys ...string) {
	t.Helper()

	for _, key := range keys {
		_, err := master.WriteString(key)
		if err != nil {
			t.Error(err)
		}
	}
}

// The keys end a shell that takes no input and prints nothing, within a second.
func TestShellLeave(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, want string
		answers    bool
	}{
		{name: "silent workload", want: stillRunning, answers: false},
		{name: "takes the kill", want: commandKill, answers: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			silent := make(chan struct{})

			t.Cleanup(func() { close(silent) })

			var pressed time.Time

			_, err := leaveShell(t, func() error {
				if !test.answers {
					<-silent
				}

				return nil
			}, func(ctx context.Context, master *os.File, waits <-chan struct{}) (workload.Exit, error) {
				typeKeys(t, master, "\x03")
				<-waits // Now the shell's input takes nothing more.
				typeKeys(t, master, "\x03", "\x03", "exit\r")

				pressed = time.Now()

				typeKeys(t, master, plainP, plainQ)
				<-ctx.Done()

				return workload.Exit{}, io.ErrClosedPipe
			})
			if took := time.Since(pressed); took >= time.Second {
				t.Errorf("shell returned after %v", took)
			}

			if !errors.Is(err, context.Canceled) || err.Error() != test.want {
				t.Fatalf("error %v, want %q", err, test.want)
			}
		})
	}
}

// A shell that has ended by itself keeps its status, also if the keys follow.
func TestShellLeaveAfterEnd(t *testing.T) {
	t.Parallel()

	code, err := leaveShell(t, func() error { return nil },
		func(ctx context.Context, master *os.File, _ <-chan struct{}) (workload.Exit, error) {
			typeKeys(t, master, plainP+plainQ)
			<-ctx.Done()

			return workload.Exit{Code: 3}, nil
		})
	if code != 3 || err != nil {
		t.Fatalf("shell status %d, error %v", code, err)
	}
}

// manyReads is more input than can wait for a shell: a read takes at most 4 KiB.
func manyReads() string {
	var data strings.Builder

	for line := 0; data.Len() < 5<<20; line++ {
		// Each key of the leave keys alone, and both with a key between them.
		fmt.Fprintf(&data, "%d "+plainP+" "+plainQ+" "+plainP+"a"+plainQ+"\r", line)
	}

	return data.String()
}

// typeUntilFull types data beside the caller, and returns once the terminal takes
// no more. The test's cleanup ends a write that still waits.
func typeUntilFull(ctx context.Context, master io.StringWriter, data string) {
	var typed atomic.Int64

	go func() {
		for piece := range slices.Chunk([]byte(data), 1024) {
			_, err := master.WriteString(string(piece))
			if err != nil {
				return
			}

			typed.Add(1)
		}
	}()

	// No event says that nobody reads the terminal anymore.
	for last := int64(-1); last != typed.Load() && ctx.Err() == nil; {
		last = typed.Load()

		time.Sleep(200 * time.Millisecond) // ast-grep-ignore: go-testing-024 -- A real terminal.
	}
}

// More input than can wait for the shell doesn't hold up its end.
func TestShellEndsWithFullInput(t *testing.T) {
	t.Parallel()

	code, err := leaveShell(t, func() error { return nil },
		func(ctx context.Context, master *os.File, _ <-chan struct{}) (workload.Exit, error) {
			typeUntilFull(ctx, master, manyReads())

			return workload.Exit{Code: 3}, nil
		})
	if code != 3 || err != nil {
		t.Fatalf("shell status %d, error %v", code, err)
	}
}

// Without the leave keys, a shell that doesn't read for a while still gets each
// byte once and in order.
func TestShellInput(t *testing.T) {
	t.Parallel()

	master, slave := openShellPTY(t)
	want := manyReads()

	start := func(ctx context.Context, _ workload.Command, _ io.Writer) (port.Process, error) {
		input := shellInput{
			ctx: ctx, entered: make(chan struct{}, 1), gate: make(chan struct{}),
			got: make(chan []byte), WriteCloser: nil,
		}
		wait := func() (workload.Exit, error) {
			typeUntilFull(ctx, master, want)
			close(input.gate)

			got := make([]byte, 0, len(want))

			for len(got) < len(want) {
				select {
				case data := <-input.got:
					got = append(got, data...)
				case <-ctx.Done():
					return workload.Exit{}, errors.Join(ctx.Err())
				}
			}

			if string(got) != want {
				t.Errorf("the shell got %d bytes, which differ from the %d typed",
					len(got), len(want))
			}

			return workload.Exit{Code: 3}, nil
		}

		return shellProcess{Process: nil, stdin: input, wait: wait, killable: false}, nil
	}

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	guest := shellGuest{Guest: nil, start: start}

	code, err := interact(ctx, guest, xterm, slave, io.Discard, io.Discard, nil)
	if code != 3 || err != nil {
		t.Fatalf("shell status %d, error %v", code, err)
	}
}

// The wait for the kill ends after killWait.
func TestKillUnreachableWait(t *testing.T) {
	t.Parallel()

	for _, delay := range []time.Duration{0, killWait - 1, killWait + 1, time.Second} {
		synctest.Test(t, func(t *testing.T) {
			started := time.Now()
			proc := killedShell{
				Process: nil, stdin: nil, wait: nil, killable: false,
				signal: func() error {
					time.Sleep(delay)

					return nil
				},
			}

			ctx, cancel := context.WithCancelCause(t.Context())
			cancel(errLeft)

			err := killUnreachable(t.Context(), ctx, proc, io.ErrClosedPipe)
			took, want := time.Since(started), commandKill

			if delay > killWait {
				want = stillRunning
			}

			if err == nil || err.Error() != want || took != min(delay, killWait) {
				t.Errorf("kill answers after %v: error %v after %v", delay, err, took)
			}

			time.Sleep(time.Second) // The late signal ends inside the bubble.
		})
	}
}

var errSize = errors.New("wrong size")

// resizing is a shell whose window changes.
type resizing struct {
	slave   *os.File
	sent    chan workload.TerminalSize
	running atomic.Int32 // Calls of resize.
}

// change also sends the signal, because the system does that only for a program that
// has this terminal as its own.
func (r *resizing) change(size workload.TerminalSize) error {
	return errors.Join(
		pty.Setsize(r.slave, &pty.Winsize{Rows: size.Rows, Cols: size.Columns, X: 0, Y: 0}),
		unix.Kill(os.Getpid(), unix.SIGWINCH),
	)
}

// resize waits until the test takes the size, and always fails.
func (r *resizing) resize(ctx context.Context, size workload.TerminalSize) error {
	r.running.Add(1)
	defer r.running.Add(-1)

	select {
	case r.sent <- size:
	case <-ctx.Done():
		time.Sleep(200 * time.Millisecond) // The end waits for this, too.
	}

	return io.ErrClosedPipe
}

// arrives takes sizes until want. Only a resize that already ran can have an older one.
func (r *resizing) arrives(ctx context.Context, want workload.TerminalSize) error {
	var got workload.TerminalSize

	for range 2 {
		select {
		case got = <-r.sent:
		case <-ctx.Done():
			return errors.Join(ctx.Err())
		}

		if got == want {
			return nil
		}

		if got.Rows == 0 || got.Columns == 0 {
			break
		}
	}

	return fmt.Errorf("%w: got %v, want %v", errSize, got, want)
}

func (r *resizing) play(ctx context.Context, run *rapid.T) {
	var (
		newest workload.TerminalSize
		err    error
	)

	side := rapid.Uint16Range(0, 3)

	for range rapid.IntRange(1, 20).Draw(run, "changes") {
		newest.Rows, newest.Columns = side.Draw(run, "rows"), side.Draw(run, "columns")
		err = errors.Join(err, r.change(newest))
	}

	if newest.Rows > 0 && newest.Columns > 0 {
		err = errors.Join(err, r.arrives(ctx, newest))
	}

	if err != nil {
		run.Fatal(err)
	}
}

// The shell gets the window's newest size, also if that changed during the start, and
// never a zero. A resize that fails changes nothing, and none runs after the shell.
// The real terminal and signals rule out a synctest bubble.
func TestShellResize(t *testing.T) {
	t.Parallel()

	_, slave := openShellPTY(t)
	early := workload.TerminalSize{Rows: 33, Columns: 100}
	shell := new(resizing)
	shell.slave, shell.sent = slave, make(chan workload.TerminalSize)

	start := func(ctx context.Context, _ workload.Command, _ io.Writer) (port.Process, error) {
		_, writer := io.Pipe()

		wait := func() (workload.Exit, error) {
			err := shell.arrives(ctx, early)
			if err != nil {
				return workload.Exit{}, err
			}

			rapid.Check(t, func(run *rapid.T) { shell.play(ctx, run) })

			err = shell.change(early)

			for shell.running.Load() == 0 && ctx.Err() == nil {
				time.Sleep(time.Millisecond)
			}

			return workload.Exit{Code: 3}, err
		}

		return shellProcess{
			Process: nil, stdin: writer, wait: wait, killable: false,
			resize: func(size workload.TerminalSize) error { return shell.resize(ctx, size) },
		}, shell.change(early)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	guest := shellGuest{Guest: nil, start: start}

	code, err := interact(ctx, guest, xterm, slave, io.Discard, io.Discard, nil)
	if calls := shell.running.Load(); code != 3 || err != nil || ctx.Err() != nil || calls != 0 {
		t.Fatalf("status %d, error %v, %d calls still run", code, err, calls)
	}
}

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

func checkLoginShell(t *testing.T, userShell, terminalType, want string) {
	t.Helper()

	const passwdPath = "/etc/passwd"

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

func checkRetainedRun(t *testing.T, terminal, command, output string) {
	t.Helper()

	var run workload.LocalRun

	run.Command, run.Streams.Terminal = []string{"sh", "-c", command}, terminal
	run.Options.Image = "alpine:3.23"

	var stdin io.Reader
	if terminal != "" {
		_, stdin = openShellPTY(t)
		run.Streams.Input = true
	}

	var stderr bytes.Buffer

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()

	began := sync.OnceValue(time.Now)
	stdout := &writes{Buffer: bytes.Buffer{}}
	stdout.seen = func() {
		// go-testing-024: Pace the live VM's output at 150 kB per second.
		time.Sleep(time.Until(began().Add(time.Duration(stdout.Len()) * time.Second / 150_000)))
	}

	code, err := (Workloads{}).Run(ctx, run, stdin, stdout, &stderr)

	workloadID, _, _ := strings.Cut(stderr.String(), "\n")
	if code != 7 || err != nil || stdout.String() != output {
		t.Errorf("run with terminal %q returned %d, %v, %d output bytes and stderr %q",
			terminal, code, err, stdout.Len(), stderr.String())
	}

	checkRetainedExit(t, workloadID)
	t.Logf("run with terminal %q returned %d and released the VM", terminal, code)
}

func checkRetainedExit(t *testing.T, workloadID string) {
	t.Helper()

	var workloads Workloads

	t.Cleanup(func() {
		err := workloads.Delete(context.Background(), workloadID)
		if err != nil {
			t.Errorf("delete %q: %v", workloadID, err)
		}
	})

	requireSupervisorStopped(t, workloadID)

	pinned := "ghcr.io/tbhb-dev/afakt-vm-base-arm64@sha256:"

	view, err := workloads.View(t.Context(), workloadID)
	if err != nil || view.State != workload.LocalExited || view.ExitCode == nil ||
		*view.ExitCode != 7 || !strings.HasPrefix(view.VMImage, pinned) {
		t.Fatalf("view after shutdown: %+v, %v", view, err)
	}

	for _, disk := range []string{"work", "scratch"} {
		_, err := os.Stat(filepath.Join(view.Folder, disk))
		if err != nil {
			t.Error(err)
		}
	}
}

func requireSupervisorStopped(t *testing.T, workloadID string) {
	t.Helper()

	local, err := provider(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	lock, err := host.New().WaitLock(
		ctx, filepath.Join(local.Folder(workloadID), "owner"), files.Shared,
	)
	if lock != nil {
		err = errors.Join(err, lock.Unlock())
	}

	if err != nil || lock == nil {
		t.Fatal("the supervisor kept the VM:", err)
	}
}

func TestExitedWorkloadDoesNotDial(t *testing.T) {
	t.Setenv("AFAKT_STORAGE_ASSETS", shortFolder(t))
	dir, listener, end := heldSocket(t)

	asked := make(chan byte, 8)
	go ignore(t, listener, asked, end)

	silent := Workloads{answerWait: 100 * time.Millisecond}
	args := []string{"whoami"}

	_, err := silent.Exec(t.Context(), "held", args, nil, io.Discard, io.Discard)
	if err == nil || len(asked) != 1 {
		t.Fatalf("exec with a live supervisor: %v, %d dials", err, len(asked))
	}

	<-asked

	err = os.WriteFile(filepath.Join(dir, "exited"), []byte("7"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	_, execErr := silent.Exec(t.Context(), "held", args, nil, io.Discard, io.Discard)
	_, shellErr := silent.Shell(t.Context(), "held", "", nil, io.Discard, io.Discard)

	for _, err := range []error{execErr, shellErr} {
		if !errors.Is(err, workload.ErrStopped) ||
			!strings.Contains(err.Error(), "has ended with status 7") {
			t.Errorf("command after exit: %v", err)
		}
	}

	if len(asked) != 0 {
		t.Fatalf("%d dials after the exit", len(asked))
	}
}

func TestStartImageDigest(t *testing.T) {
	t.Parallel()

	ref, got := workload.PrivateImage+"@sha256:"+strings.Repeat("a", 64), ""

	var prov vmprovider.Provider

	prov.Assets = t.TempDir()
	capture := func(_ vmprovider.Provider, spec workload.WorkloadSpec) error {
		got = spec.ImageRef

		return nil
	}
	_, err := start(prov, workload.LocalOptions{Image: ref}, []string{trueCommand}, capture)

	if err != nil || got != ref {
		t.Fatalf("started %q (err %v), want %q", got, err, ref)
	}
}
