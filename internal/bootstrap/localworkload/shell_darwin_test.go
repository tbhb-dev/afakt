// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Exercise the terminal lifecycle with a fake guest.

import (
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
	"sync/atomic"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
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

					if scenario == normalExit {
						return checkInput(t, master, reader, stdout)
					}

					return workload.Exit{}, failWait(ctx, cancel, scenario)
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

// failWait returns the error of a wait that ends without the shell's status.
func failWait(ctx context.Context, cancel context.CancelFunc, scenario string) error {
	switch scenario {
	case canceled:
		cancel()
		<-ctx.Done()

		return errors.Join(ctx.Err())
	case killed:
		cancel()
		<-ctx.Done()
	}

	// The error of a cut stream says nothing about the cause.
	return io.ErrUnexpectedEOF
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
