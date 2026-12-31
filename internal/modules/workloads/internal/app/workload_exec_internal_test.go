// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// folderGuest records the folder of the last command.
type folderGuest struct {
	Guest

	folder string
}

//nolint:ireturn // Guest.Start returns the process port.
func (g *folderGuest) Start(
	_ context.Context, cmd workloads.Command, _, _ io.Writer,
) (Process, error) {
	g.folder = cmd.Dir

	return nil, io.ErrClosedPipe
}

func TestStartsInWorkspace(t *testing.T) {
	t.Parallel()

	var forExec, forShell folderGuest

	out, args := io.Discard, []string{"true"}
	_, execErr := Exec(t.Context(), found(&forExec), faultNames{}, "", args, nil, out, out, nil)
	_, shellErr := Shell(
		t.Context(),
		found(&forShell),
		faultNames{},
		new(idle),
		"",
		"",
		os.Stdin,
		out,
		out,
		nil,
	)

	if !errors.Is(execErr, io.ErrClosedPipe) || forExec.folder != workspaceDir {
		t.Errorf("exec started in %q: %v", forExec.folder, execErr)
	}

	if !errors.Is(shellErr, io.ErrClosedPipe) || forShell.folder != workspaceDir {
		t.Errorf("shell started in %q: %v", forShell.folder, shellErr)
	}
}

// found is a workload that answers at once.
func found(guest Guest) standIn {
	return entering(func(context.Context) (Guest, error) { return guest, nil })
}

// A signal ends the context. That counts even if the workload has answered by then, and
// guest records each start. Enter can also hang without looking at the context.
func TestInterruptedBeforeStart(t *testing.T) {
	t.Parallel()

	var guest folderGuest

	ended := endedContext{Context: t.Context()}
	fails := entering(func(context.Context) (Guest, error) { return nil, os.ErrNotExist })

	for name, run := range map[string]func(context.Context, Local) (int, error){
		"exec": func(ctx context.Context, local Local) (int, error) {
			return Exec(ctx, local, faultNames{}, "", []string{"true"}, nil, io.Discard, io.Discard, nil)
		},
		"shell": func(ctx context.Context, local Local) (int, error) {
			return Shell(ctx, local, faultNames{}, new(idle), "", "", os.Stdin, io.Discard, io.Discard, nil)
		},
	} {
		ctx, cancel := context.WithCancel(t.Context())
		hangs := entering(func(connecting context.Context) (Guest, error) {
			cancel()

			if connecting.Err() == nil {
				t.Error("the connection goes on")
			}

			<-t.Context().Done()

			return nil, os.ErrNotExist
		})

		_, answered := run(ended, found(&guest))
		_, failed := run(ended, fails)
		_, hung := run(ctx, hangs)

		for _, err := range []error{answered, failed, hung} {
			if !errors.Is(err, context.Canceled) || fmt.Sprint(err) != notStarted {
				t.Errorf("%s: %v, %v, %v", name, answered, failed, hung)
			}
		}
	}

	if guest.folder != "" {
		t.Error("a command started after the interrupt")
	}
}

// endedContext has ended, but its reader hasn't seen that yet.
//
//nolint:containedctx // It stands in for a context.
type endedContext struct{ context.Context }

func (endedContext) Done() <-chan struct{} { return nil }
func (endedContext) Err() error            { return context.Canceled }

// The end of a context can fail a start before anyone sees it.
func TestFailedByContext(t *testing.T) {
	t.Parallel()

	ctx := endedContext{Context: t.Context()}

	_, err := begin(ctx, nil, func() {}, func() (Process, error) { return nil, ctx.Err() })
	if err == nil || err.Error() != maybeStarted {
		t.Errorf("start: %v", err)
	}
}

// cleanUp is how long a waitingGuest needs once its context has ended.
const cleanUp = 100 * time.Millisecond

// waitingGuest ends the start of a command only after its context has ended.
type waitingGuest struct {
	Guest

	starting chan struct{} // Closed when Start is called.
	ended    chan struct{} // Closed when Start returns.
	// proc is what Start returns, as if the command had started just before the end
	// of the context. Without it, Start fails.
	proc Process
}

func newWaitingGuest() waitingGuest {
	return waitingGuest{nil, make(chan struct{}), make(chan struct{}), nil}
}

//nolint:ireturn // Guest.Start returns the process port.
func (g waitingGuest) Start(
	ctx context.Context, _ workloads.Command, _, _ io.Writer,
) (Process, error) {
	defer close(g.ended)

	close(g.starting)
	<-ctx.Done()
	time.Sleep(cleanUp)

	if g.proc != nil {
		return g.proc, nil
	}

	return nil, errors.Join(ctx.Err())
}

// killable records the signals to a command that has started.
type killable struct {
	Process

	sent chan workloads.Signal
}

func (p killable) Signal(sig workloads.Signal) error {
	p.sent <- sig

	return nil
}

type startCase struct {
	events []workloads.Signal // "" is the end of the CLI's context.
	waits  bool               // The exec waits for the end of the start.
}

// An interrupt cancels the start and waits for its end. Only a second signal ends
// this wait. The CLI's context ends with the first one, before or after it. A
// command that starts all the same is killed.
func TestExecInterruptedDuringStart(t *testing.T) {
	t.Parallel()

	for _, test := range []startCase{
		{[]workloads.Signal{""}, true},
		{[]workloads.Signal{workloads.Interrupt}, true},
		{[]workloads.Signal{workloads.Terminate}, true},
		{[]workloads.Signal{"", workloads.Interrupt}, true},
		{[]workloads.Signal{workloads.Interrupt, ""}, true},
		{[]workloads.Signal{workloads.Interrupt, workloads.Interrupt}, false},
		{[]workloads.Signal{"", workloads.Interrupt, workloads.Terminate}, false},
		{[]workloads.Signal{workloads.Terminate, "", workloads.Interrupt}, false},
	} {
		for _, starts := range []bool{false, true} {
			t.Run(fmt.Sprint(test.events, starts), func(t *testing.T) {
				t.Parallel()

				synctest.Test(t, func(t *testing.T) { t.Helper(); test.check(t, starts) })
			})
		}
	}
}

// A second signal also ends the wait for a kill that the workload doesn't answer.
func TestInterruptedDuringKill(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		t.Helper()

		ctx, cancel := context.WithCancel(t.Context())
		proc := killable{Process: nil, sent: make(chan workloads.Signal)}
		signals := make(chan workloads.Signal)

		go func() {
			signals <- workloads.Interrupt

			synctest.Wait() // The kill waits now, because nobody takes it.

			signals <- workloads.Interrupt
		}()

		_, err := begin(t.Context(), signals, cancel, func() (Process, error) {
			<-ctx.Done()

			return proc, nil
		})
		if sig := <-proc.sent; sig != workloads.Kill || fmt.Sprint(err) != maybeStarted {
			t.Errorf("signal %v, error %v", sig, err)
		}
	})
}

func (test startCase) check(t *testing.T, starts bool) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	guest, signals := newWaitingGuest(), make(chan workloads.Signal, 2)
	proc := killable{Process: nil, sent: make(chan workloads.Signal, 2)}

	if starts {
		guest.proc = proc
	}

	go func() {
		<-guest.starting

		for _, event := range test.events {
			if event == "" {
				cancel()
			} else {
				signals <- event
			}

			synctest.Wait()
		}
	}()

	connect := entering(func(context.Context) (Guest, error) { return guest, nil })
	began := time.Now()

	_, err := Exec(ctx, connect, faultNames{}, "", nil, nil, io.Discard, io.Discard, signals)
	took, killed := time.Since(began), len(proc.sent) == 1 && <-proc.sent == workloads.Kill

	if !errors.Is(err, context.Canceled) || err.Error() != maybeStarted ||
		(took == cleanUp) != test.waits || killed != (starts && test.waits) {
		t.Errorf("%v after %v, killed: %v", err, took, killed)
	}

	<-guest.ended // The bubble fails if the context of Start never ends.
}

// quietProcess is a command that reads its input to the end, and then works for
// workTime. Without an end, it waits.
type quietProcess struct {
	Guest

	ignores bool // whether it ignores an interrupt
	began   time.Time
	got     int           // bytes of input
	closed  time.Duration // when the input ended, or 0
	ended   chan struct{}
	end     func(error)
	err     error
}

const workTime = 200 * time.Millisecond

func newQuietProcess(ignores bool) *quietProcess {
	proc := new(quietProcess)
	proc.ignores, proc.began, proc.ended = ignores, time.Now(), make(chan struct{})

	var once sync.Once

	proc.end = func(err error) { once.Do(func() { proc.err = err; close(proc.ended) }) }

	return proc
}

//nolint:ireturn // Guest.Start returns the process port.
func (p *quietProcess) Start(
	context.Context, workloads.Command, io.Writer, io.Writer,
) (Process, error) {
	return p, nil
}

func (p *quietProcess) Stdin() io.WriteCloser { return p }

func (*quietProcess) Resize(workloads.TerminalSize) error { return workloads.ErrUnsupported }

func (p *quietProcess) Write(data []byte) (int, error) {
	select {
	case <-p.ended:
		return 0, io.ErrClosedPipe
	default:
		p.got += len(data)

		return len(data), nil
	}
}

// Close waits for the command, as for one that reads slowly.
func (p *quietProcess) Close() error {
	p.closed = time.Since(p.began)

	time.AfterFunc(workTime, func() { p.end(nil) })
	<-p.ended

	return nil
}

func (p *quietProcess) Signal(sig workloads.Signal) error {
	if sig == workloads.Kill || !p.ignores {
		p.end(nil)
	}

	return nil
}

func (p *quietProcess) Wait() (workloads.Exit, error) {
	<-p.ended

	return workloads.Exit{Code: 0}, p.err
}

const (
	nothing    = "nothing"
	interrupts = "interrupt"
	ignored    = "ignored interrupt"
	loses      = "lost connection"
	unreadable = "unreadable source"
)

var errInput = errors.New("made up")

// inputCase is what happens to an exec with input.
type inputCase struct {
	gaps  []time.Duration // before each byte, and the last one before the source ends
	event string
	after time.Duration // from the end of the source to the event, and negative before it
}

// times returns when the source ends, and when the event comes. That's never at the
// same instant as anything else.
func (c inputCase) times() (time.Duration, time.Duration) {
	var end time.Duration
	for _, gap := range c.gaps {
		end += gap
	}

	return end, max(0, end+c.after) + time.Microsecond
}

// before returns how many bytes the source gives before a time.
func (c inputCase) before(limit time.Duration) int {
	var written time.Duration

	for count, gap := range c.gaps[:len(c.gaps)-1] {
		written += gap
		if written > limit {
			return count
		}
	}

	return len(c.gaps) - 1
}

// inputResult is what the command got, and what exec returned.
type inputResult struct {
	bytes            int
	closed, returned time.Duration // when the input ended, or 0, and when exec did
	message          string
	interrupted      bool
}

func (c inputCase) want() inputResult {
	end, event := c.times()
	closed := end + endDelay
	finished := closed + workTime
	all := len(c.gaps) - 1

	if c.event == unreadable {
		return inputResult{all, 0, end, "read standard input: made up" + partInput, false}
	}

	if c.event == nothing || event > finished {
		return inputResult{all, closed, finished, "<nil>", false}
	}

	got, part := all, ""
	if event < closed {
		got, closed, part = c.before(event), 0, partInput
	}

	switch {
	case c.event == loses:
		return inputResult{got, closed, event, "made up" + part, false}
	case c.event == interrupts:
		return inputResult{got, closed, event, commandEnded + part, true}
	case closed > 0: // The command ends by itself before the kill.
		return inputResult{got, closed, finished, commandEnded, true}
	default:
		return inputResult{got, closed, event + interruptGrace, commandKill + part, true}
	}
}

func (c inputCase) run() inputResult {
	_, event := c.times()
	proc := newQuietProcess(c.event == ignored)
	signals := make(chan workloads.Signal, 2)
	reader, writer := io.Pipe()

	var writing sync.WaitGroup

	writing.Go(func() {
		for _, gap := range c.gaps[:len(c.gaps)-1] {
			time.Sleep(gap)

			_, _ = writer.Write([]byte("a"))
		}

		time.Sleep(c.gaps[len(c.gaps)-1])

		if c.event == unreadable {
			_ = writer.CloseWithError(errInput)
		} else {
			_ = writer.Close()
		}
	})

	time.AfterFunc(event, func() {
		switch c.event {
		case loses:
			proc.end(errInput)
		case interrupts, ignored:
			signals <- workloads.Interrupt
		}
	})

	connect := entering(func(context.Context) (Guest, error) { return proc, nil })
	_, err := Exec(
		context.Background(),
		connect,
		faultNames{},
		"",
		nil,
		reader,
		io.Discard,
		io.Discard,
		signals,
	)
	returned := time.Since(proc.began)

	time.Sleep(time.Minute) // Nothing may arrive later either.

	_ = reader.Close()

	writing.Wait()
	synctest.Wait()

	interrupted := errors.Is(err, context.Canceled)

	return inputResult{proc.got, proc.closed, returned, fmt.Sprint(err), interrupted}
}

// Only an input that has ended without an interrupt ends for the command. The end
// of the source can come first, because Ctrl-C ends the program before exec too.
func TestInputEnd(t *testing.T) {
	t.Parallel()

	check := func(t *testing.T, test inputCase) string {
		t.Helper()

		var got inputResult // rapid can't fail inside of the bubble

		synctest.Test(t, func(*testing.T) { got = test.run() })

		if want := test.want(); got != want {
			return fmt.Sprintf("%+v:\n got %+v\nwant %+v", test, got, want)
		}

		return ""
	}

	// The writer of the pipe ends one second after Ctrl-C.
	late := inputCase{[]time.Duration{0, 2 * time.Second}, ignored, -time.Second}
	if wrong := check(t, late); wrong != "" {
		t.Error(wrong)
	}

	millis := func(from, to int) *rapid.Generator[time.Duration] {
		return rapid.Map(rapid.IntRange(from, to), func(count int) time.Duration {
			return time.Duration(count) * time.Millisecond
		})
	}
	events := []string{nothing, interrupts, ignored, loses, unreadable}

	rapid.Check(t, func(draw *rapid.T) {
		wrong := check(t, inputCase{
			gaps: rapid.SliceOfN(rapid.OneOf(millis(0, 3), millis(0, 5000)), 1, 6).
				Draw(draw, "gaps"),
			event: rapid.SampledFrom(events).Draw(draw, "event"),
			after: rapid.OneOf(millis(-10, 350), millis(-9000, 0)).Draw(draw, "after"),
		})
		if wrong != "" {
			draw.Fatal(wrong)
		}
	})
}

// silent is a workload that doesn't answer. It notes how long it got.
type silent struct{ wait time.Duration }

//nolint:ireturn // It stands in for a Local.
func (s *silent) Enter(_ context.Context, _ string, wait time.Duration) (Guest, error) {
	s.wait = wait

	return nil, os.ErrDeadlineExceeded
}

func (*silent) Exited(context.Context, string) (int, bool, error) { return 0, false, nil }

// Exec and Shell give a silent workload one minute, and pass on why they gave up.
func TestSilentWorkload(t *testing.T) {
	t.Parallel()

	var (
		forExec, forShell silent
		terminal          struct{ Terminal } // Nothing may ask it.
	)

	out, args := io.Discard, []string{"ls"}
	_, execErr := Exec(t.Context(), &forExec, faultNames{}, "held", args, nil, out, out, nil)
	_, shellErr := Shell(
		t.Context(),
		&forShell,
		faultNames{},
		terminal,
		"held",
		"",
		nil,
		out,
		out,
		nil,
	)

	if !errors.Is(execErr, os.ErrDeadlineExceeded) || forExec.wait != time.Minute {
		t.Errorf("exec after %v: %v", forExec.wait, execErr)
	}

	if !errors.Is(shellErr, os.ErrDeadlineExceeded) || forShell.wait != time.Minute {
		t.Errorf("shell after %v: %v", forShell.wait, shellErr)
	}
}

// A second signal ends the wait without the grace of the first one, and exec doesn't
// say that it killed a command that may go on.
func TestExecSecondInterruptUnanswered(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		silent := newStubborn(nil)
		silent.mute = true

		defer close(silent.killed) // It ends the wait for the command.

		signals := make(chan workloads.Signal)

		go func() {
			time.Sleep(time.Second) // By then, the command runs.

			signals <- workloads.Interrupt

			signals <- workloads.Interrupt
		}()

		started := time.Now()
		local := entering(func(context.Context) (Guest, error) { return silent, nil })
		_, err := Exec(
			t.Context(),
			local,
			faultNames{},
			"",
			nil,
			nil,
			io.Discard,
			io.Discard,
			signals,
		)
		took := time.Since(started)

		if err == nil || err.Error() != stillRunning || took != 2*time.Second {
			t.Errorf("a silent workload: error %v after %v", err, took)
		}

		first, second := <-silent.sent, <-silent.sent
		if first != workloads.Kill && second != workloads.Kill {
			t.Errorf("sent %s and %s, but no kill", first, second)
		}
	})
}
