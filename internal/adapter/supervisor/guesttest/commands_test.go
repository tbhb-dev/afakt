// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guesttest_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	"go.tbhb.dev/afakt/internal/guest/tasklog"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

const big = 1 << 20 // more output than the streams take without a reader

// process is a command in the guest.
type process struct {
	*io.PipeWriter // to its input

	log    *tasklog.Log
	signal chan guestv1.SignalName
	ended  chan struct{}
}

func (p *process) ExitCode(context.Context) (*int, error) {
	<-p.ended

	return new(7), nil
}

func (p *process) CloseWrite() error { return p.Close() } //nolint:wrapcheck // as it is

func (p *process) Resize(_ context.Context, width, height uint32) error {
	_, err := fmt.Fprintf(p.log.Writer(tasklog.Stderr), "%dx%d", width, height)

	return err //nolint:wrapcheck // as it is
}

// run is the program itself. The others wait for a signal.
func (p *process) run(program string, input io.Reader) {
	out := p.log.Writer(tasklog.Stdout)

	switch program {
	case "cat":
		_, _ = io.Copy(out, input)
	case "big":
		_, _ = out.Write(make([]byte, big))
	case "full": // a full disk, so some output is lost
		_, _ = io.WriteString(out, "kept")

		p.log.Fail(io.ErrShortWrite)
	default:
		_, _ = io.WriteString(out, string(<-p.signal))
	}
}

// box runs commands in the guest of a testVM, as clients of its control socket. A
// command's ID starts with its program, and runs once.
type box struct {
	*testVM

	t             *testing.T
	guest         *supervisor.Guest
	conn          *hostconn.Session
	router        *control.Router
	before, after time.Duration // the guest's delays: of a start, and of its streams
	streams       chan error    // how the guest's end of each command's streams ended

	mu   sync.Mutex
	runs map[string]chan guestv1.SignalName // of each command that ran
}

// commands is a Guest as a control.Backend. It doesn't have Attach yet.
type commands struct {
	*supervisor.Guest
	missing
}

type missing struct{ control.Backend }

// onBox runs test in virtual time.
func onBox(t *testing.T, test func(*box)) {
	t.Helper()

	synctest.Test(t, func(t *testing.T) {
		machine := &box{ //nolint:exhaustruct_v5 // the rest starts at zero
			testVM: newMachine(t), t: t,
			streams: make(chan error, 100), runs: map[string]chan guestv1.SignalName{},
		}
		//nolint:exhaustruct_v5 // no containerd
		machine.calls.Health = answer[guestv1.HealthParams](guestv1.HealthResult{UptimeMs: 42})
		machine.calls.Exec, machine.calls.Signal = machine.exec, machine.signal
		machine.guest, machine.conn = machine.connect(t)
		backend := commands{machine.guest, missing{nil}}
		machine.router, _ = control.NewRouter(backend, slog.New(slog.DiscardHandler))

		test(machine)
	})
}

func (b *box) signal(_ context.Context, params guestv1.SignalParams) (struct{}, error) {
	b.runs[*params.TaskId] <- params.Signal

	return struct{}{}, nil
}

func (b *box) exec(_ context.Context, params guestv1.ExecParams) (guestv1.ExecResult, error) {
	time.Sleep(b.before)

	program, result := params.Command.Args[0], guestv1.ExecResult{ExecId: params.Id, Started: true}
	if program == "nosuch" {
		err := errors.New("no \x1b[2Jprogram") //nolint:err113 // any error

		return result, &hostconn.CallError{Code: guestv1.ErrorCodeNotFound, Reason: "a", Err: err}
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	log, err := tasklog.Create(b.t.TempDir(), params.Id)
	if err != nil || log == nil || b.runs[params.Id] != nil {
		panic(fmt.Sprint(params.Id, " ran twice, or has no log: ", err))
	}

	output, _ := log.Attach(0)
	input, writer := io.Pipe()
	proc := &process{writer, log, make(chan guestv1.SignalName, 2), make(chan struct{})}
	b.runs[params.Id] = proc.signal

	//nolint:contextcheck // a command outlives its call
	context.AfterFunc(b.t.Context(), func() { _ = input.Close(); proc.signal <- "KILL" })

	go func() {
		proc.run(program, input)
		_ = input.Close()

		close(proc.ended)
		log.Close()
	}()

	if program == "deaf" { // It never opens the stream of its input.
		params.Tunnel.InputId = control.TunnelIDs().InputId
	}

	//nolint:contextcheck // and so do its streams
	go func() {
		time.Sleep(b.after)

		task := &hostconn.Task{Process: proc, Output: output}
		b.streams <- b.conn.ServeExec(b.t.Context(), params.Id, *params.Tunnel, task)
	}()

	return result, nil
}

// call sends one request. The end of ctx is a client that leaves.
func (b *box) call(ctx context.Context, name string, params, result any) (*control.Stream, error) {
	near, far := net.Pipe()

	go b.router.Serve(ctx, far)

	err := control.Call(ctx, near, name, params, result)

	return control.NewStream(near), err
}

func params(id string) guestv1.ExecParams {
	program, _, _ := strings.Cut(id, "-")

	return guestv1.ExecParams{ //nolint:exhaustruct_v5 // the required ones
		//nolint:exhaustruct_v5 // no folder or variables
		Id: id, Command: guestv1.Command{Args: []string{program}}, Tunnel: control.TunnelIDs(),
	}
}

func (b *box) start(id string) *control.Stream {
	stream, err := b.call(b.t.Context(), "exec", params(id), nil)
	if err != nil {
		panic(err)
	}

	return stream
}

// read returns the output, its length, the error output, the exit code, and the
// error.
func read(stream *control.Stream) string {
	var out, errs strings.Builder

	code, err := stream.Copy(&out, &errs)
	_ = stream.Close()

	return fmt.Sprintf("%.9q %d %q %d %v", out.String(), out.Len(), errs.String(), code, err)
}

// cat runs a command that sends its input back.
func (b *box) cat(id string) string {
	stream := b.start(id)
	_ = stream.Resize(guestv1.TtySize{Width: 80, Height: 24})
	_, _ = stream.Write([]byte("abc"))
	_ = stream.CloseWrite()

	return read(stream)
}

const (
	termed = `"TERM" 4 "" 7 <nil>`
	catted = `"abc" 3 "80x24" 7 <nil>`
	cutOff = ` 0 the connection to the guest was lost, and the command may still be running`
)

func (b *box) expect(got, want string) {
	b.t.Helper()

	if got != want {
		b.t.Errorf("got %s, want %s", got, want)
	}
}

func TestCommands(t *testing.T) {
	t.Parallel()

	onBox(t, func(box *box) {
		var healthy guestv1.HealthResult

		refused := func(params guestv1.ExecParams, want string) {
			_, err := box.call(box.t.Context(), "exec", params, nil)
			box.expect(fmt.Sprint(err), "control error "+want)
		}

		// Nobody reads the output of two commands for an hour.
		first, second := box.start("big-1"), box.start("big-2")

		time.Sleep(time.Hour)

		box.expect(box.cat("cat"), catted)

		stream, id, bare := box.start("sleep"), "sleep", params("cat-bare")
		//nolint:exhaustruct_v5 // the command alone
		term := guestv1.SignalParams{TaskId: &id, Signal: "TERM"}
		_, err := box.call(box.t.Context(), "signal", term, nil)
		_, healthErr := box.call(box.t.Context(), "health", struct{}{}, &healthy)

		box.expect(read(stream), termed)
		box.expect(fmt.Sprint(healthy.UptimeMs, err, healthErr), "42 <nil> <nil>")
		box.expect(read(box.start("full")), `"kept" 4 ""`+cutOff)

		zeros := `"` + strings.Repeat(`\x00`, 9) + `" 1048576 "" 7 <nil>`
		box.expect(read(first)+read(second), zeros+zeros)

		bare.Tunnel = nil

		refused(bare, `-32602 invalid_params: "exec needs a tunnel"`)
		refused(params("nosuch"), `-32001 a: "no \x1b[2Jprogram"`)

		// The session ends during a command.
		stream = box.start("sleep-2")
		_ = box.conn.Close()

		box.expect(read(stream), `"" 0 ""`+cutOff)
		refused(params("cat-late"), `-32006 unavailable: "guest connection lost"`)
	})
}

// Twenty commands wait for a guest that pauses for 5 minutes, and each runs once.
// Sixteen calls run at a time. Only a guest that's late for the streams loses
// output, and then no command looks like a success.
func TestPausedGuest(t *testing.T) {
	t.Parallel()

	const pause = 5 * time.Minute

	for name, test := range map[string]struct {
		asleep, before, after, took time.Duration
		want                        string
	}{
		"before the calls":   {pause, 0, 0, pause, catted},
		"during the calls":   {0, pause, 0, 2 * pause, catted},
		"before the streams": {0, 0, pause, time.Minute, `"" 0 ""` + cutOff},
	} {
		onBox(t, func(box *box) {
			began, got := time.Now(), make(chan string, 20)
			box.before, box.after = test.before, test.after
			box.until.Store(new(began.Add(test.asleep)))

			for i := range 20 {
				go func() { got <- box.cat(fmt.Sprint("cat-", i)) }()
			}

			for range 20 {
				box.expect(name+<-got, name+test.want)
			}

			time.Sleep(pause) // until the guest has come late

			box.expect(fmt.Sprint(name, time.Since(began), len(box.runs), isOver(box.guest)),
				fmt.Sprint(name, test.took+pause, 20, false))
		})
	}
}

// Commands that never read their input, and whose clients wait to send more, take
// all places for streams. The last one here has only one of its two. A command
// after that runs without streams, and its client gets an error after a minute. The
// output of the others goes on, and the end of one of them makes room.
func TestNoRoom(t *testing.T) {
	t.Parallel()

	onBox(t, func(box *box) {
		first := box.start("sleep")

		for i := range 71 {
			stream := box.start(fmt.Sprint("sleep-", i))

			go func() { _, _ = stream.Write(make([]byte, big)) }()

			synctest.Wait() // so that they take their places in turn
		}

		late := read(box.start("cat-late"))
		box.runs["sleep"] <- "TERM"

		box.expect(read(first)+late+box.cat("cat"), termed+`"" 0 ""`+cutOff+catted)
	})
}

// A client that leaves before the answer stops neither its command, which gets no
// streams, nor the next one.
func TestClientLeaves(t *testing.T) {
	t.Parallel()

	onBox(t, func(box *box) {
		box.before = time.Minute

		ctx, cancel := context.WithTimeout(box.t.Context(), time.Second)
		defer cancel()

		_, err := box.call(ctx, "exec", params("big"), nil)
		box.expect(box.cat("cat"), catted)
		box.expect(fmt.Sprint(err), "wait for the workload's answer: context deadline exceeded")
		box.expect(fmt.Sprintf("%.39v", <-box.streams), "open exec tunnel: unexpected status 404")
	})
}

// If the guest never opens the input, a write ends after a minute, and the output
// goes on. The router drops that error, so this asks the Guest itself.
func TestUnopenedInput(t *testing.T) {
	t.Parallel()

	onBox(t, func(box *box) {
		_, tunnel, _ := box.guest.Exec(box.t.Context(), params("deaf"))
		began := time.Now()
		err := tunnel.WriteFrame(shared.Frame{Channel: shared.Input, Payload: []byte("a")})

		box.runs["deaf"] <- "TERM"

		frame, readErr := tunnel.ReadFrame()
		_ = tunnel.Close()

		box.expect(fmt.Sprint(time.Since(began), err, string(frame.Payload), readErr),
			fmt.Sprint(time.Minute, guestconn.ErrNotOpened, "TERM", nil))
	})
}
