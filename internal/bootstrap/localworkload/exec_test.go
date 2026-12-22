// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Drive the signals of an exec with a fake guest.

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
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

	starting int

	mu      sync.Mutex
	signals []workload.Signal
	early   bool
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
	if err != nil {
		return nil, errors.Join(err)
	}

	return recordingProcess{Process: proc, guest: g}, nil
}

func (p recordingProcess) Signal(sig workload.Signal) error {
	p.guest.mu.Lock()
	defer p.guest.mu.Unlock()

	if sig == resume && p.guest.starting > 0 {
		p.guest.starting--

		return os.ErrProcessDone
	}

	if sig != resume {
		p.guest.signals = append(p.guest.signals, sig)
	}

	return errors.Join(p.Process.Signal(sig))
}

func (p recordingProcess) Stdin() io.WriteCloser {
	return recordingInput{WriteCloser: p.Process.Stdin(), guest: p.guest}
}

func (i recordingInput) Close() error {
	i.guest.mu.Lock()
	defer i.guest.mu.Unlock()

	i.guest.early = i.guest.early || i.guest.starting > 0

	return errors.Join(i.WriteCloser.Close())
}

func (g *recordingGuest) sent() []workload.Signal {
	g.mu.Lock()
	defer g.mu.Unlock()

	return slices.Clone(g.signals)
}

// readyOutput collects output and reports the first of it.
type readyOutput struct {
	mu    sync.Mutex
	text  strings.Builder
	once  sync.Once
	ready chan struct{}
}

func (o *readyOutput) Write(data []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.once.Do(func() { close(o.ready) })

	return o.text.Write(data) //nolint:wrapcheck // A builder never fails.
}

func (o *readyOutput) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()

	return o.text.String()
}

func newExecGuest(t *testing.T) (*recordingGuest, connector) {
	t.Helper()

	var spec workload.WorkloadSpec

	guest, err := vmprovidertest.NewProcessVMProvider().Launch(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = guest.Kill(context.Background()) })

	recording := &recordingGuest{
		Guest: guest, starting: 0, mu: sync.Mutex{}, signals: nil, early: false,
	}

	return recording, func(context.Context) (port.Guest, error) { return recording, nil }
}

func shellArgs(script string) []string { return []string{"/bin/sh", "-c", script} }

func TestExecInput(t *testing.T) {
	t.Parallel()

	large := strings.Repeat("a", 8<<20)

	for _, test := range []struct {
		name, script, want string
		input              io.Reader
		code               int
	}{
		{name: "passed and closed", script: "cat", input: strings.NewReader("hello\n"), want: "hello\n", code: 0},
		{name: "none", script: "cat", input: nil, want: "", code: 0},
		{name: "large", script: "wc -c | tr -d ' '", input: strings.NewReader(large), want: "8388608\n", code: 0},
		{name: "read in part", script: "head -c 4", input: strings.NewReader(large), want: "aaaa", code: 0},
		{name: "never read", script: "exit 7", input: strings.NewReader(large), want: "", code: 7},
		{name: "closed early", script: "exec <&-; sleep 0.2; exit 5", input: strings.NewReader(large), want: "", code: 5},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			guest, connect := newExecGuest(t)
			guest.starting = 2

			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()

			var stdout strings.Builder

			args := shellArgs(test.script)
			code, err := execute(ctx, connect, args, test.input, &stdout, io.Discard, nil)

			if code != test.code || err != nil || stdout.String() != test.want {
				t.Fatalf("status %d, error %v, output %.40q", code, err, stdout.String())
			}

			guest.mu.Lock()
			defer guest.mu.Unlock()

			if guest.early {
				t.Fatal("input was closed before the command started")
			}
		})
	}
}

func TestExecKillsOnUnreadableInput(t *testing.T) {
	t.Parallel()

	guest, connect := newExecGuest(t)
	input := iotest.ErrReader(io.ErrClosedPipe)

	args := shellArgs("exec sleep 30")

	_, err := execute(t.Context(), connect, args, input, io.Discard, io.Discard, nil)
	killed := slices.Equal(guest.sent(), []workload.Signal{workload.Kill})

	if !errors.Is(err, io.ErrClosedPipe) || !killed {
		t.Fatalf("error %v, signals %v", err, guest.sent())
	}
}

type interruptCase struct {
	name, script, message, output string
	signals                       []os.Signal
	sent                          []workload.Signal
	within                        time.Duration
}

func TestExecInterrupt(t *testing.T) {
	t.Parallel()

	const (
		handled  = `trap 'echo got; exit 0' INT TERM; echo ready; while :; do sleep 0.05; done`
		ignored  = `trap '' INT TERM; echo ready; exec sleep 30`
		received = "ready\ngot\n"
	)

	for _, test := range []interruptCase{
		{
			name: "interrupt", script: handled, signals: []os.Signal{os.Interrupt},
			sent: []workload.Signal{workload.Interrupt}, message: commandEnded, output: received,
			within: interruptGrace,
		},
		{
			name: "terminate", script: handled, signals: []os.Signal{syscall.SIGTERM},
			sent: []workload.Signal{workload.Terminate}, message: commandEnded, output: received,
			within: interruptGrace,
		},
		{
			name: "ignored", script: ignored, signals: []os.Signal{os.Interrupt},
			sent: []workload.Signal{workload.Interrupt, workload.Kill}, message: commandKill,
			output: "ready\n", within: interruptGrace + killGrace,
		},
		{
			name: "second", script: ignored, signals: []os.Signal{os.Interrupt, os.Interrupt},
			sent: []workload.Signal{workload.Interrupt, workload.Kill}, message: commandKill,
			output: "ready\n", within: interruptGrace,
		},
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
	stdout := &readyOutput{
		mu: sync.Mutex{}, text: strings.Builder{}, once: sync.Once{}, ready: make(chan struct{}),
	}
	signals := make(chan os.Signal, len(test.signals))

	// The CLI's context is canceled by the same signal.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var started time.Time

	sent := make(chan struct{})

	go func() {
		defer close(sent)

		<-stdout.ready

		started = time.Now()

		cancel()

		for _, sig := range test.signals {
			signals <- sig

			// Let the first signal reach the command before the second.
			for len(guest.sent()) == 0 {
				time.Sleep(time.Millisecond)
			}
		}
	}()

	_, err := execute(ctx, connect, shellArgs(test.script), nil, stdout, io.Discard, signals)

	<-sent

	elapsed := time.Since(started)

	if !errors.Is(err, context.Canceled) || err.Error() != test.message || elapsed >= test.within {
		t.Fatalf("error %v after %v", err, elapsed)
	}

	if !slices.Equal(guest.sent(), test.sent) || stdout.String() != test.output {
		t.Fatalf("signals %v, output %q", guest.sent(), stdout.String())
	}
}

func TestExecInterruptedBeforeStart(t *testing.T) {
	t.Parallel()

	for name, signaled := range map[string]bool{"signal": true, "context": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			signals := make(chan os.Signal, 1)
			release := make(chan struct{})

			defer close(release)

			connect := func(connecting context.Context) (port.Guest, error) {
				if signaled {
					signals <- os.Interrupt
				} else {
					cancel()
				}

				<-release

				// Canceling a launch would stop the workload.
				if connecting.Err() != nil {
					t.Error("the connection was canceled")
				}

				return nil, os.ErrNotExist
			}

			_, err := execute(ctx, connect, []string{"true"}, nil, io.Discard, io.Discard, signals)
			if !errors.Is(err, context.Canceled) || err.Error() != notStarted {
				t.Fatalf("error %v", err)
			}
		})
	}
}
