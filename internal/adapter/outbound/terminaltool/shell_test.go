// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package terminaltool_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/adapter/outbound/terminaltool"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	normalExit = "exit"
	xterm      = "xterm"
	canceled   = "canceled"
	killed     = "killed"
)

// What an interrupted shell or run says, written out again here.
const (
	maybeStarted   = "stopped waiting: the command may have run in the workload"
	commandKill    = "killed the command in the workload"
	stillRunning   = "the command may still be running in the workload"
	stoppedWaiting = "stopped waiting, so the workload stops its command"
)

// inside is an app.Local with one guest, whose main process goes on.
type inside struct{ port.Guest }

//nolint:ireturn // It gives back the guest that the test put inside.
func (i inside) Enter(context.Context, string, time.Duration) (port.Guest, error) {
	return i.Guest, nil
}

func (inside) Exited(context.Context, string) (int, bool, error) { return 0, false, nil }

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

// The keys that leave a shell, as usual terminals send them.
const plainP, plainQ = "\x10", "\x11"

// interact runs a shell in the guest on a real terminal.
func interact(
	ctx context.Context, guest port.Guest, stdin *os.File, stdout, stderr io.Writer,
	signals <-chan os.Signal,
) (int, error) {
	code, err := app.Shell(ctx, inside{guest}, terminaltool.Terminal{}, "", xterm,
		stdin, stdout, stderr, signals)

	return code, errors.Join(err)
}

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

	master, slave := openSized(t)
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

	code, err := interact(ctx, guest, slave, &stdout, io.Discard, nil)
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

	_, slave := openSized(t)

	before, err := term.GetState(int(slave.Fd()))
	if err != nil {
		t.Fatal(err)
	}

	signals, ended := make(chan os.Signal), make(chan struct{})
	guest := shellGuest{
		Guest: nil,
		start: func(ctx context.Context, _ workload.Command, _ io.Writer) (port.Process, error) {
			defer close(ended)

			signals <- os.Interrupt

			<-ctx.Done()

			return nil, errors.Join(ctx.Err())
		},
	}

	_, err = interact(t.Context(), guest, slave, io.Discard, io.Discard, signals)
	if !errors.Is(err, context.Canceled) || err.Error() != maybeStarted {
		t.Fatalf("error %v", err)
	}

	<-ended

	after, err := term.GetState(int(slave.Fd()))
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("terminal changed: %v", err)
	}
}

// goneTerminal is a real terminal until the shell runs. Then its descriptor leads to
// a file that isn't one.
type goneTerminal struct {
	terminaltool.Terminal

	file *os.File
}

//nolint:ireturn // Terminal.Raw returns the console.
func (g goneTerminal) Raw(ctx context.Context, _ int) (app.Console, error) {
	console, err := g.Terminal.Raw(ctx, int(g.file.Fd()))

	return console, errors.Join(err)
}

// A terminal that goes away during the start must not leave the shell running.
func TestShellKilledWithoutTerminal(t *testing.T) {
	t.Parallel()

	_, slave := openSized(t)

	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = null.Close() }()

	sent := make(chan workload.Signal, 1)
	guest := shellGuest{
		Guest: nil,
		start: func(context.Context, workload.Command, io.Writer) (port.Process, error) {
			var shell killedShell

			shell.signal = func(sig workload.Signal) error {
				sent <- sig

				return nil
			}

			return shell, nil
		},
	}

	terminal := goneTerminal{Terminal: terminaltool.Terminal{}, file: null}

	_, err = app.Shell(t.Context(), inside{guest}, terminal, "", xterm,
		slave, io.Discard, io.Discard, nil)
	if err == nil || len(sent) != 1 || <-sent != workload.Kill {
		t.Fatalf("error %v", err)
	}
}

func TestShellRestoresTerminalAfterPanic(t *testing.T) {
	t.Parallel()

	_, slave := openSized(t)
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

		_, _ = interact(t.Context(), guest, slave, io.Discard, io.Discard, nil)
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

	signal func(workload.Signal) error
}

func (p killedShell) Signal(sig workload.Signal) error { return p.signal(sig) }

// leaveShell runs a shell that takes no input, and returns what interact did. The
// terminal has to be the same afterward.
func leaveShell(
	t *testing.T, signal func(workload.Signal) error,
	wait func(context.Context, *os.File, <-chan struct{}) (workload.Exit, error),
) (int, error) {
	t.Helper()

	master, slave := openSized(t)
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
	code, err := interact(ctx, guest, slave, io.Discard, io.Discard, nil)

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

			_, err := leaveShell(t, func(workload.Signal) error {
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

// A closed terminal ends the client. Its shell gets no signal and goes on.
func TestShellLosesTerminal(t *testing.T) {
	t.Parallel()

	master, slave := openSized(t)
	guest := shellGuest{
		Guest: nil,
		start: func(ctx context.Context, _ workload.Command, _ io.Writer) (port.Process, error) {
			return killedShell{
				signal: func(sig workload.Signal) error {
					t.Errorf("the shell got %v", sig)

					return nil
				},
				Process: nil, stdin: nil, killable: true,
				wait: func() (workload.Exit, error) {
					_ = master.Close()

					<-ctx.Done() // The stream ends, or the shell would wait for its client.

					return workload.Exit{}, io.ErrClosedPipe
				},
			}, nil
		},
	}

	// The real terminal rules out a synctest bubble.
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	_, err := interact(ctx, guest, slave, io.Discard, io.Discard, nil)
	if !strings.Contains(fmt.Sprint(err), stillRunning) || ctx.Err() != nil {
		t.Fatalf("error %v, context %v", err, ctx.Err())
	}
}

// A shell that has ended by itself keeps its status, also if the keys follow.
func TestShellLeaveAfterEnd(t *testing.T) {
	t.Parallel()

	code, err := leaveShell(t, func(workload.Signal) error { return nil },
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

	code, err := leaveShell(t, func(workload.Signal) error { return nil },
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

	master, slave := openSized(t)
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

	code, err := interact(ctx, guest, slave, io.Discard, io.Discard, nil)
	if code != 3 || err != nil {
		t.Fatalf("shell status %d, error %v", code, err)
	}
}
