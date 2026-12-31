// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package run_test

import (
	"context"
	"io"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/run"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/signals"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

// EIO, below, is an error of this type.
var _ error = syscall.Errno(0)

// limit is how long a test waits for what has to happen at once.
const limit = 5 * time.Second

// lines collects what a run writes, also from several goroutines.
type lines struct {
	strings.Builder

	written chan struct{}
}

func newLines() *lines { return &lines{written: make(chan struct{}, 64)} }

func (l *lines) Write(data []byte) (int, error) {
	count, err := l.Builder.Write(data)
	l.written <- struct{}{}

	return count, err
}

// stalled is a destination that nobody reads.
type stalled struct {
	entered chan struct{}
	release <-chan struct{}
}

func newStalled(t *testing.T) stalled {
	t.Helper()

	release := make(chan struct{})
	t.Cleanup(func() { close(release) })

	return stalled{entered: make(chan struct{}, 8), release: release}
}

func (s stalled) Write(data []byte) (int, error) {
	s.entered <- struct{}{}
	<-s.release

	return len(data), nil
}

type failsWith struct{ err error }

func (f failsWith) Write([]byte) (int, error) { return 0, f.err }

type running struct {
	fake   *fakeServer
	caught chan signals.Signal
	gone   chan struct{}
	done   chan int
	errs   *strings.Builder
}

// begin starts a run whose command writes once and then runs on until a stop.
func begin(t *testing.T, fake *fakeServer, change func(*run.Request)) *running {
	t.Helper()

	var stdout, stderr strings.Builder

	started := &running{
		fake: fake, caught: make(chan signals.Signal), gone: make(chan struct{}),
		done: make(chan int, 1), errs: new(strings.Builder),
	}
	request := baseRequest(fake, &stdout, &stderr, started.errs)
	request.Signals.Interrupts, request.Signals.Gone = started.caught, started.gone
	request.AttendInterval = time.Millisecond

	if change != nil {
		change(&request)
	}

	go func() {
		err := run.Run(t.Context(), fake, request)
		started.done <- cli.Exit(err, started.errs, cli.OutputMode{Format: "", Agent: false})
	}()

	return started
}

func (r *running) send(t *testing.T, signal signals.Signal) {
	t.Helper()

	select {
	case r.caught <- signal:
	case <-time.After(limit):
		t.Fatalf("the run doesn't take %s", signal)
	}
}

func (r *running) code(t *testing.T) int {
	t.Helper()

	select {
	case code := <-r.done:
		return code
	case <-time.After(limit):
		t.Fatal("the run doesn't end")

		return 0
	}
}

func wait(t *testing.T, ready <-chan struct{}, what string) {
	t.Helper()

	select {
	case <-ready:
	case <-time.After(limit):
		t.Fatal("no " + what)
	}
}

// untilStopped is a command that prints what it does at its stop.
func untilStopped(fake *fakeServer, reading chan<- struct{}) func(*run.Request) {
	return func(request *run.Request) {
		request.Ops.Follow = func(
			ctx context.Context, _ run.Server, _, _ string, _ time.Duration, out, _ io.Writer,
		) error {
			close(reading)

			select {
			case <-fake.stopped:
			case <-ctx.Done():
				return ctx.Err()
			}

			_, err := io.WriteString(out, "cleaned up\n")

			return err
		}
	}
}

// The first Ctrl-C reaches the command as INT, and a SIGTERM as TERM. The run goes
// on printing, and returns the command's status.
func TestRunFirstSignal(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		signal signals.Signal
		status int
		asks   string
	}{
		"Ctrl-C":            {signals.Interrupt, 130, "INT 10s"},
		"SIGTERM":           {signals.Terminate, 143, "TERM 10s"},
		"handled, and left": {signals.Interrupt, 0, "INT 10s"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fake := newFakeServer()
			fake.starts = []*workloads.WorkloadStart{
				endedStart(workloads.WorkloadStartOutcomeStopped, test.status, "Stopped"),
			}
			printed, reading := newLines(), make(chan struct{})
			started := begin(t, fake, func(request *run.Request) {
				untilStopped(fake, reading)(request)
				request.Out = printed
			})

			wait(t, reading, "output")
			started.send(t, test.signal)

			code := started.code(t)
			if code != test.status || printed.String() != "cleaned up\n" ||
				!slices.Equal(fake.bodies(), []string{test.asks}) {
				t.Errorf("code %d, printed %q, stops %q, errs %q",
					code, printed.String(), fake.bodies(), started.errs.String())
			}
		})
	}
}

// A second signal ends the command without the wait, and the run returns 2 at once,
// also while nobody reads its output.
func TestRunSecondSignal(t *testing.T) {
	t.Parallel()

	fake := newFakeServer()
	blocked := newStalled(t)
	fake.stdout = "much"
	fake.followOpen = true
	started := begin(t, fake, func(request *run.Request) { request.Out = blocked })

	wait(t, blocked.entered, "output")
	started.send(t, signals.Interrupt)
	wait(t, fake.stopped, "stop")

	began := time.Now()
	started.send(t, signals.Interrupt)

	code := started.code(t)
	if code != 2 || time.Since(began) > time.Second ||
		!slices.Equal(fake.bodies(), []string{"INT 10s", "INT 0s"}) {
		t.Errorf("code %d after %v, stops %q, errs %q",
			code, time.Since(began), fake.bodies(), started.errs.String())
	}
}

// Output that nobody reads holds up neither signal, and doesn't end the signs of life.
func TestRunAttendsWhileItsOutputIsBlocked(t *testing.T) {
	t.Parallel()

	fake := newFakeServer()
	blocked := newStalled(t)
	fake.stdout = "much"
	started := begin(t, fake, func(request *run.Request) { request.Out = blocked })

	wait(t, blocked.entered, "output")

	before := fake.alive.Load()
	for deadline := time.Now().Add(limit); fake.alive.Load() < before+3; {
		if time.Now().After(deadline) {
			t.Fatal("no more signs of life")
		}

		time.Sleep(time.Millisecond)
	}

	started.send(t, signals.Terminate)
	wait(t, fake.stopped, "stop")
	started.send(t, signals.Terminate)

	if code := started.code(t); code != 2 {
		t.Errorf("code %d", code)
	}
}

// A signal before the command has started leaves no status, so the run returns 2.
func TestRunSignalBeforeTheCommandStarted(t *testing.T) {
	t.Parallel()

	fake := newFakeServer()
	fake.starts = []*workloads.WorkloadStart{
		endedStart(workloads.WorkloadStartOutcomeStopped, -1, ""),
	}
	reading := make(chan struct{})
	started := begin(t, fake, untilStopped(fake, reading))

	wait(t, reading, "output")
	started.send(t, signals.Interrupt)

	if code := started.code(t); code != 2 {
		t.Errorf("code %d, errs %q", code, started.errs.String())
	}
}

// A signal while the server hasn't answered the create waits for the answer, which
// gives the ID to stop. A second one doesn't wait.
func TestRunSignalsDuringCreate(t *testing.T) {
	t.Parallel()

	for name, again := range map[string]bool{"once": false, "twice": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fake := newFakeServer()
			fake.starts = []*workloads.WorkloadStart{
				endedStart(workloads.WorkloadStartOutcomeStopped, -1, ""),
			}
			asked, answer := make(chan struct{}), make(chan struct{})
			started := begin(t, fake, func(request *run.Request) {
				create := request.Ops.Create
				request.Ops.Create = func(
					ctx context.Context, server run.Server, spec run.Spec,
				) (*workloads.Workload, error) {
					close(asked)
					<-answer

					return create(ctx, server, spec)
				}
			})

			wait(t, asked, "create")
			started.send(t, signals.Interrupt)

			if again {
				started.send(t, signals.Interrupt)
			} else {
				close(answer)
			}

			code := started.code(t)
			if again {
				close(answer)

				if code != 2 || !strings.Contains(started.errs.String(), "may have created") {
					t.Errorf("code %d, errs %q", code, started.errs.String())
				}

				return
			}

			if code != 2 || !slices.Equal(fake.bodies(), []string{"INT 10s"}) {
				t.Errorf("code %d, stops %q", code, fake.bodies())
			}
		})
	}
}

// A terminal that's gone ends only the run: the server stops the command later.
func TestRunTerminalGone(t *testing.T) {
	t.Parallel()

	for name, leave := range map[string]func(*testing.T, *running){
		"SIGHUP": func(_ *testing.T, r *running) { close(r.gone) },
		"a console that closes": func(t *testing.T, r *running) {
			t.Helper()
			r.send(t, signals.Terminate)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fake := newFakeServer()
			fake.followOpen = true
			started := begin(t, fake, func(request *run.Request) {
				request.Signals.TerminateMeansGone = true
			})

			for deadline := time.Now().Add(limit); fake.alive.Load() == 0; {
				if time.Now().After(deadline) {
					t.Fatal("no sign of life")
				}

				time.Sleep(time.Millisecond)
			}

			leave(t, started)

			if code := started.code(t); code != 2 || len(fake.bodies()) != 0 {
				t.Errorf("code %d, stops %q", code, fake.bodies())
			}
		})
	}
}

// A closed terminal can fail a write with EIO before its SIGHUP arrives.
func TestRunClosedTerminalAsksNoStop(t *testing.T) {
	t.Parallel()

	fake := newFakeServer()
	fake.stdout = "hi"
	started := begin(t, fake, func(request *run.Request) {
		request.Out = failsWith{syscall.EIO}
	})

	if code := started.code(t); code != 2 || len(fake.bodies()) != 0 {
		t.Errorf("code %d, stops %q", code, fake.bodies())
	}
}
