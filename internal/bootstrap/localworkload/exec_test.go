// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Drive the signals of an exec with a fake guest.

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/vmprovidertest"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const trueCommand = "true"

// What an interrupted command says, written out again here.
const (
	notStarted     = "no command was started in the workload"
	maybeStarted   = "stopped waiting: the command may have run in the workload"
	commandEnded   = "the command in the workload ended"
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

// recordingGuest runs host processes and records the signals sent to them.
type recordingGuest struct {
	port.Guest

	sent    chan workload.Signal
	waiting chan struct{} // Closed once the caller waits for its command.
}

type recordingProcess struct {
	port.Process

	guest *recordingGuest
}

//nolint:ireturn // Guest.Start returns the process port.
func (g *recordingGuest) Start(
	ctx context.Context, cmd workload.Command, stdout, stderr io.Writer,
) (port.Process, error) {
	cmd.Dir = "" // The host has no /workspace.
	proc, err := g.Guest.Start(ctx, cmd, stdout, stderr)

	return recordingProcess{Process: proc, guest: g}, errors.Join(err)
}

func (p recordingProcess) Wait() (workload.Exit, error) {
	close(p.guest.waiting)

	exit, err := p.Process.Wait()

	return exit, errors.Join(err)
}

func (p recordingProcess) Signal(sig workload.Signal) error {
	p.guest.sent <- sig

	return errors.Join(p.Process.Signal(sig))
}

func newExecGuest(t *testing.T) *recordingGuest {
	t.Helper()

	var spec workload.WorkloadSpec

	guest, err := vmprovidertest.NewProcessVMProvider().Launch(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}

	recording := new(recordingGuest)
	recording.Guest, recording.sent = guest, make(chan workload.Signal, 4)
	recording.waiting = make(chan struct{})

	return recording
}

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

			guest := newExecGuest(t)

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

	guest := newExecGuest(t)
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
