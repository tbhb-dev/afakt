// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload //nolint:testpackage // Drive the signals of an exec with a fake guest.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider/vmprovidertest"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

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

func newExecGuest(t *testing.T) (*recordingGuest, connector) {
	t.Helper()

	var spec workload.WorkloadSpec

	guest, err := vmprovidertest.NewProcessVMProvider().Launch(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}

	recording := new(recordingGuest)
	recording.Guest, recording.sent = guest, make(chan workload.Signal, 4)
	recording.waiting = make(chan struct{})

	return recording, func(context.Context) (port.Guest, error) { return recording, nil }
}

func shellArgs(script string) []string { return []string{"/bin/sh", "-c", script} }

// folderGuest records the folder of the last command.
type folderGuest struct {
	port.Guest

	folder string
}

//nolint:ireturn // Guest.Start returns the process port.
func (g *folderGuest) Start(
	_ context.Context, cmd workload.Command, _, _ io.Writer,
) (port.Process, error) {
	g.folder = cmd.Dir

	return nil, io.ErrClosedPipe
}

func TestStartsInWorkspace(t *testing.T) {
	t.Parallel()

	for folder, want := range map[string]string{"": "/workspace", "/tmp": "/tmp"} {
		var command workload.Command

		command.Dir = folder
		guest := new(folderGuest)

		_, err := workspaceGuest{Guest: guest}.Start(t.Context(), command, nil, nil)
		if !errors.Is(err, io.ErrClosedPipe) || guest.folder != want {
			t.Errorf("folder %q: started in %q, error %v", folder, guest.folder, err)
		}
	}
}

func TestTerminalCommand(t *testing.T) {
	t.Parallel()

	word := rapid.OneOf(
		rapid.Just(""),
		rapid.SampledFrom([]string{
			"-t", "--", "-i", "a b", "'quoted'", `"double"`, "$HOME; echo x",
		}),
		rapid.String(),
	)

	rapid.Check(t, func(draw *rapid.T) {
		args := rapid.SliceOfN(word, 1, 8).Draw(draw, "args")
		terminalType := rapid.OneOf(rapid.Just(""), rapid.Just("xterm-256color"), rapid.String()).
			Draw(draw, "term")
		size := workload.TerminalSize{
			Rows:    rapid.Uint16().Draw(draw, "rows"),
			Columns: rapid.Uint16().Draw(draw, "cols"),
		}

		wantTerm := terminalType
		if wantTerm == "" {
			wantTerm = "dumb"
		}

		cmd := terminalCommand(args, terminalType, size)
		if !cmd.TTY || !slices.Equal(cmd.Args, args) || cmd.Dir != "" ||
			!slices.Equal(cmd.Env, []string{"TERM=" + wantTerm}) ||
			cmd.Size == nil || *cmd.Size != size {
			draw.Fatalf("terminalCommand(%q, %q, %v) = %+v", args, terminalType, size, cmd)
		}
	})
}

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

			var stdout strings.Builder

			args := shellArgs(test.script)
			code, err := execute(t.Context(), connect, args, test.input, &stdout, io.Discard, nil)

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

// endedContext has ended, but its reader hasn't seen that yet.
//
//nolint:containedctx // It stands in for a context.
type endedContext struct{ context.Context }

func (endedContext) Done() <-chan struct{} { return nil }
func (endedContext) Err() error            { return context.Canceled }

// The end of a context can fail a call before anyone sees it.
func TestFailedByContext(t *testing.T) {
	t.Parallel()

	ctx := endedContext{Context: t.Context()}

	_, err := await(ctx, nil, func() (port.Guest, error) { return nil, ctx.Err() })
	if err == nil || err.Error() != notStarted {
		t.Errorf("connection: %v", err)
	}

	_, err = begin(ctx, nil, func() {}, func() (port.Process, error) { return nil, ctx.Err() })
	if err == nil || err.Error() != maybeStarted {
		t.Errorf("start: %v", err)
	}
}

// cleanUp is how long a waitingGuest needs once its context has ended.
const cleanUp = 100 * time.Millisecond

// waitingGuest ends the start of a command only after its context has ended.
type waitingGuest struct {
	port.Guest

	starting chan struct{} // Closed when Start is called.
	ended    chan struct{} // Closed when Start returns.
	// proc is what Start returns, as if the command had started just before the end
	// of the context. Without it, Start fails.
	proc port.Process
}

func newWaitingGuest() waitingGuest {
	return waitingGuest{nil, make(chan struct{}), make(chan struct{}), nil}
}

//nolint:ireturn // Guest.Start returns the process port.
func (g waitingGuest) Start(
	ctx context.Context, _ workload.Command, _, _ io.Writer,
) (port.Process, error) {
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
	port.Process

	sent chan workload.Signal
}

func (p killable) Signal(sig workload.Signal) error {
	p.sent <- sig

	return nil
}

type startCase struct {
	events []os.Signal // nil is the end of the CLI's context.
	waits  bool        // The exec waits for the end of the start.
}

// An interrupt cancels the start and waits for its end. Only a second signal ends
// this wait. The CLI's context ends with the first one, before or after it. A
// command that starts all the same is killed.
func TestExecInterruptedDuringStart(t *testing.T) {
	t.Parallel()

	for _, test := range []startCase{
		{[]os.Signal{nil}, true},
		{[]os.Signal{os.Interrupt}, true},
		{[]os.Signal{syscall.SIGTERM}, true},
		{[]os.Signal{nil, os.Interrupt}, true},
		{[]os.Signal{os.Interrupt, nil}, true},
		{[]os.Signal{os.Interrupt, os.Interrupt}, false},
		{[]os.Signal{nil, os.Interrupt, syscall.SIGTERM}, false},
		{[]os.Signal{syscall.SIGTERM, nil, os.Interrupt}, false},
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
		proc := killable{Process: nil, sent: make(chan workload.Signal)}
		signals := make(chan os.Signal)

		go func() {
			signals <- os.Interrupt

			synctest.Wait() // The kill waits now, because nobody takes it.

			signals <- os.Interrupt
		}()

		_, err := begin(t.Context(), signals, cancel, func() (port.Process, error) {
			<-ctx.Done()

			return proc, nil
		})
		if sig := <-proc.sent; sig != workload.Kill || fmt.Sprint(err) != maybeStarted {
			t.Errorf("signal %v, error %v", sig, err)
		}
	})
}

func (test startCase) check(t *testing.T, starts bool) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	guest, signals := newWaitingGuest(), make(chan os.Signal, 2)
	proc := killable{Process: nil, sent: make(chan workload.Signal, 2)}

	if starts {
		guest.proc = proc
	}

	go func() {
		<-guest.starting

		for _, event := range test.events {
			if event == nil {
				cancel()
			} else {
				signals <- event
			}

			synctest.Wait()
		}
	}()

	connect := func(context.Context) (port.Guest, error) { return guest, nil }
	began := time.Now()

	_, err := execute(ctx, connect, nil, nil, io.Discard, io.Discard, signals)
	took, killed := time.Since(began), len(proc.sent) == 1 && <-proc.sent == workload.Kill

	if !errors.Is(err, context.Canceled) || err.Error() != maybeStarted ||
		(took == cleanUp) != test.waits || killed != (starts && test.waits) {
		t.Errorf("%v after %v, killed: %v", err, took, killed)
	}

	<-guest.ended // The bubble fails if the context of Start never ends.
}

// quietProcess is a command that reads its input to the end, and then works for
// workTime. Without an end, it waits.
type quietProcess struct {
	port.Guest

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
	context.Context, workload.Command, io.Writer, io.Writer,
) (port.Process, error) {
	return p, nil
}

func (p *quietProcess) Stdin() io.WriteCloser { return p }

func (*quietProcess) Resize(workload.TerminalSize) error { return workload.ErrUnsupported }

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

func (p *quietProcess) Signal(sig workload.Signal) error {
	if sig == workload.Kill || !p.ignores {
		p.end(nil)
	}

	return nil
}

func (p *quietProcess) Wait() (workload.Exit, error) {
	<-p.ended

	return workload.Exit{Code: 0}, p.err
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
	signals := make(chan os.Signal, 2)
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
			signals <- os.Interrupt
		}
	})

	connect := func(context.Context) (port.Guest, error) { return proc, nil }
	_, err := execute(context.Background(), connect, nil, reader, io.Discard, io.Discard, signals)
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
