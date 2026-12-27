// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

var _ error = (*exec.ExitError)(nil)

// What an interrupted command says, written out again here.
const (
	commandEnded = "the command in the workload ended"
	commandKill  = "killed the command in the workload"
)

// hostGuest runs its commands on this computer, and records the signals sent to them.
type hostGuest struct {
	port.Guest

	sent    chan workload.Signal
	waiting chan struct{} // Closed once the caller waits for its command.
}

func newHostGuest() *hostGuest {
	return &hostGuest{
		Guest: nil, sent: make(chan workload.Signal, 4), waiting: make(chan struct{}),
	}
}

//nolint:ireturn // Guest.Start returns the process port.
func (g *hostGuest) Start(
	ctx context.Context, cmd workload.Command, stdout, stderr io.Writer,
) (port.Process, error) {
	//nolint:gosec // The tests' own commands.
	command := exec.CommandContext(ctx, cmd.Args[0], cmd.Args[1:]...)
	command.Stdout, command.Stderr = stdout, stderr

	stdin, err := command.StdinPipe()

	return hostProcess{command: command, stdin: stdin, guest: g}, errors.Join(err, command.Start())
}

// started starts a command that the test then waits for.
//
//nolint:ireturn // Guest.Start returns the process port.
func (g *hostGuest) started(t *testing.T, stdout io.Writer, args ...string) port.Process {
	t.Helper()

	var command workload.Command

	command.Args = args

	proc, err := g.Start(t.Context(), command, stdout, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	return proc
}

type hostProcess struct {
	command *exec.Cmd
	stdin   io.WriteCloser
	guest   *hostGuest
}

func (p hostProcess) Stdin() io.WriteCloser { return p.stdin }

func (hostProcess) Resize(workload.TerminalSize) error { return workload.ErrUnsupported }

func (p hostProcess) Wait() (workload.Exit, error) {
	close(p.guest.waiting)

	err := p.command.Wait()
	if _, ended := errors.AsType[*exec.ExitError](err); ended {
		err = nil
	}

	return workload.Exit{Code: p.command.ProcessState.ExitCode()}, errors.Join(err)
}

func (p hostProcess) Signal(sig workload.Signal) error {
	p.guest.sent <- sig

	signals := map[workload.Signal]os.Signal{
		workload.Interrupt: os.Interrupt, workload.Terminate: syscall.SIGTERM,
		workload.Hangup: syscall.SIGHUP, workload.Kill: os.Kill,
	}

	return errors.Join(p.command.Process.Signal(signals[sig]))
}

// inside is an app.Local with one guest, whose main process goes on.
type inside struct{ port.Guest }

//nolint:ireturn // It gives back the guest that the test put inside.
func (i inside) Enter(context.Context, string, time.Duration) (port.Guest, error) {
	return i.Guest, nil
}

func (inside) Exited(context.Context, string) (int, bool, error) { return 0, false, nil }

func shellArgs(script string) []string { return []string{"/bin/sh", "-c", script} }

func TestExecInput(t *testing.T) {
	t.Parallel()

	large := strings.Repeat("a", 8<<20)
	input := func() io.Reader { return strings.NewReader(large) }

	for _, test := range []struct {
		script string
		input  io.Reader
		want   string // The command's standard output.
		code   int
		err    error
	}{
		{"cat", strings.NewReader("hello\n"), "hello\n", 0, nil},
		{"cat", nil, "", 0, nil},
		{"wc -c | tr -d ' '", input(), "8388608\n", 0, nil},
		{"head -c 4", input(), "aaaa", 0, nil},
		{"exit 7", input(), "", 7, nil},
		{"exec <&-; sleep 0.2; exit 5", input(), "", 5, nil},
		{"exec sleep 30", iotest.ErrReader(io.ErrClosedPipe), "", 0, io.ErrClosedPipe},
	} {
		t.Run(test.script, func(t *testing.T) {
			t.Parallel()

			guest := newHostGuest()

			var stdout strings.Builder

			args := shellArgs(test.script)
			code, err := app.Exec(
				t.Context(), inside{guest}, "", args, test.input, &stdout, io.Discard, nil,
			)

			killed := err == nil || <-guest.sent == workload.Kill

			ok := code == test.code && errors.Is(err, test.err) && stdout.String() == test.want
			if !ok || !killed {
				t.Fatalf("status %d, error %v, output %.40q", code, err, stdout.String())
			}
		})
	}
}

type interruptCase struct {
	name, script    string
	signal          os.Signal
	again           bool
	sent            []workload.Signal
	message, output string
}

func TestExecInterrupt(t *testing.T) {
	t.Parallel()

	const (
		handled = `trap 'echo got; exit 0' INT TERM; echo ready; while :; do sleep 0.05; done`
		ignored = `trap '' INT TERM; echo ready; exec sleep 30`
		got     = "ready\ngot\n"
	)

	killed := []workload.Signal{workload.Interrupt, workload.Kill}
	terminated := []workload.Signal{workload.Terminate}

	for _, test := range []interruptCase{
		{"interrupt", handled, os.Interrupt, false, killed[:1], commandEnded, got},
		{"terminate", handled, syscall.SIGTERM, false, terminated, commandEnded, got},
		{"ignored", ignored, os.Interrupt, false, killed, commandKill, "ready\n"},
		{"second", ignored, os.Interrupt, true, killed, commandKill, "ready\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			test.check(t)
		})
	}
}

func (test interruptCase) check(t *testing.T) {
	t.Helper()

	guest := newHostGuest()
	signals := make(chan os.Signal, 2)
	reader, writer := io.Pipe()
	output := make(chan string, 1)

	// The CLI's context is canceled by the same signal.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var started time.Time

	sent := []workload.Signal{}

	go func() {
		buffered := bufio.NewReader(reader)
		ready, _ := buffered.ReadString('\n')

		// The output can arrive before Start has returned. An interrupt then
		// only says that the command may have started.
		if ready != "" {
			<-guest.waiting
		}

		started = time.Now()

		cancel()

		signals <- test.signal

		// Let the first signal reach the command before the second.
		if test.again {
			first := <-guest.sent
			sent = append(sent, first)

			signals <- test.signal
		}

		rest, _ := io.ReadAll(buffered)
		output <- ready + string(rest)
	}()

	_, err := app.Exec(
		ctx, inside{guest}, "", shellArgs(test.script), nil, writer, io.Discard, signals,
	)

	_ = writer.Close()
	stdout := <-output
	elapsed := time.Since(started)

	for len(guest.sent) > 0 {
		sent = append(sent, <-guest.sent)
	}

	// A second signal doesn't wait out the first one's grace of 3 seconds.
	ok := errors.Is(err, context.Canceled) && err.Error() == test.message && stdout == test.output
	if !ok || !slices.Equal(sent, test.sent) || test.again && elapsed >= 3*time.Second {
		t.Fatalf("error %v, output %q, signals %v after %v", err, stdout, sent, elapsed)
	}
}
