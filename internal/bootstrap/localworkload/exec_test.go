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
	"sync/atomic"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/vmprovidertest"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// recordingGuest runs host processes and records the signals sent to them.
// Like the real guest, it can't signal a command until the command has started.
type recordingGuest struct {
	port.Guest

	starting atomic.Int32
	early    atomic.Bool
	sent     chan workload.Signal
}

type recordingProcess struct {
	port.Process

	guest *recordingGuest
}

type recordingInput struct {
	io.WriteCloser

	guest *recordingGuest
}

//nolint:ireturn // Guest.Start returns the process port.
func (g *recordingGuest) Start(
	ctx context.Context, cmd workload.Command, stdout, stderr io.Writer,
) (port.Process, error) {
	proc, err := g.Guest.Start(ctx, cmd, stdout, stderr)

	return recordingProcess{Process: proc, guest: g}, errors.Join(err)
}

func (p recordingProcess) Signal(sig workload.Signal) error {
	if sig != resume {
		p.guest.sent <- sig
	} else if p.guest.starting.Add(-1) >= 0 {
		return os.ErrProcessDone
	}

	return errors.Join(p.Process.Signal(sig))
}

func (p recordingProcess) Stdin() io.WriteCloser {
	return recordingInput{WriteCloser: p.Process.Stdin(), guest: p.guest}
}

func (i recordingInput) Close() error {
	i.guest.early.Store(i.guest.starting.Load() > 0)

	return errors.Join(i.WriteCloser.Close())
}

func newExecGuest(t *testing.T) (*recordingGuest, connector) {
	t.Helper()

	var spec workload.WorkloadSpec

	guest, err := vmprovidertest.NewProcessVMProvider().Launch(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}

	recording := new(recordingGuest)
	recording.Guest, recording.sent = guest, make(chan workload.Signal, 4)

	return recording, func(context.Context) (port.Guest, error) { return recording, nil }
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

			guest, connect := newExecGuest(t)
			guest.starting.Store(2)

			var stdout strings.Builder

			args := shellArgs(test.script)
			code, err := execute(t.Context(), connect, args, test.input, &stdout, io.Discard, nil)

			killed := err == nil || <-guest.sent == workload.Kill

			ok := code == test.code && errors.Is(err, test.err) && stdout.String() == test.want
			if !ok || !killed || guest.early.Load() {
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

	guest, connect := newExecGuest(t)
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

	_, err := execute(ctx, connect, shellArgs(test.script), nil, writer, io.Discard, signals)

	_ = writer.Close()
	stdout := <-output
	elapsed := time.Since(started)

	for len(guest.sent) > 0 {
		sent = append(sent, <-guest.sent)
	}

	// A second signal doesn't wait out the first one's grace.
	ok := errors.Is(err, context.Canceled) && err.Error() == test.message && stdout == test.output
	if !ok || !slices.Equal(sent, test.sent) || test.again && elapsed >= interruptGrace {
		t.Fatalf("error %v, output %q, signals %v after %v", err, stdout, sent, elapsed)
	}
}

// The CLI's context is canceled by the signal that the exec receives.
func TestExecInterruptedBeforeStart(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	connect := func(connecting context.Context) (port.Guest, error) {
		cancel()

		// Canceling a launch would stop the workload.
		if connecting.Err() != nil {
			t.Error("the connection was canceled")
		}

		<-t.Context().Done() // The exec doesn't wait for the connection.

		return nil, os.ErrNotExist
	}

	_, err := execute(ctx, connect, []string{"true"}, nil, io.Discard, io.Discard, nil)
	if !errors.Is(err, context.Canceled) || err.Error() != notStarted {
		t.Fatalf("error %v", err)
	}
}

// A main process gets one signal and no kill, unlike an exec.
func TestWait(t *testing.T) {
	t.Parallel()

	for script, want := range map[string]error{
		`trap 'cat; exit 130' INT; echo; while :; do sleep 0.05; done`: nil,
		`trap '' INT; echo; exec sleep 30`:                             context.Canceled,
	} {
		t.Run(script, func(t *testing.T) {
			t.Parallel()

			guest, _ := newExecGuest(t)
			reader, writer := io.Pipe()
			signals := make(chan os.Signal, 2)

			go func() {
				lines := bufio.NewReader(reader)
				_, _ = lines.ReadString('\n')
				signals <- os.Interrupt

				if want != nil {
					signals <- os.Interrupt
				}

				_, _ = io.Copy(io.Discard, lines)
			}()

			var command workload.Command

			command.Args = shellArgs(script)

			proc, err := guest.Start(t.Context(), command, writer, io.Discard)
			if err != nil {
				t.Fatal(err)
			}

			defer func() { _ = proc.Signal(workload.Kill) }()

			code, err := wait(proc, strings.NewReader("input"), signals)
			if !errors.Is(err, want) || want == nil && code != 130 {
				t.Fatal(code, err)
			}
		})
	}
}
