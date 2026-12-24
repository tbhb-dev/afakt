// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guesttest_test

import (
	"bytes"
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
	*io.PipeWriter // to input

	input  *io.PipeReader
	log    *tasklog.Log
	signal chan guestv1.SignalName
	ended  chan struct{}
}

func (p *process) ExitCode(context.Context) (*int, error) {
	<-p.ended

	return new(7), nil
}

func (p *process) CloseWrite() error { return p.Close() }

func (p *process) Resize(_ context.Context, width, height uint32) error {
	_, err := fmt.Fprintf(p.log.Writer(tasklog.Stderr), "%dx%d", width, height)

	return err
}

// run is the program itself.
func (p *process) run(program string) {
	out := p.log.Writer(tasklog.Stdout)

	switch program {
	case "cat":
		_, _ = io.Copy(out, p.input)
	case "sleep", "deaf":
		_, _ = io.WriteString(out, string(<-p.signal))
	case "big":
		_, _ = out.Write(make([]byte, big))
	case "full": // a full disk, so some output is lost
		_, _ = io.WriteString(out, "kept")
		p.log.Fail(io.ErrShortWrite)
	}
}

// computer runs commands in the guest of a testVM, and is a client of the control
// socket. A command's ID starts with its program, and runs once.
type computer struct {
	*testVM

	t             *testing.T
	guest         *supervisor.Guest
	conn          *hostconn.Session
	router        *control.Router
	before, after time.Duration // the guest's delays: of a start, and of its streams
	streams       chan error    // how the guest's end of each command's streams ended

	mu   sync.Mutex
	runs map[string]*process
}

// commands is a Guest as a control.Backend. It doesn't have Attach yet.
type commands struct {
	*supervisor.Guest
	missing
}

type missing struct{ control.Backend }

// onComputer runs test in virtual time.
func onComputer(t *testing.T, test func(*testing.T, *computer)) {
	t.Helper()

	synctest.Test(t, func(t *testing.T) {
		pc := &computer{ //nolint:exhaustruct_v5 // the rest starts at zero
			testVM: newMachine(t), t: t,
			streams: make(chan error, 32), runs: map[string]*process{},
		}
		healthy := guestv1.HealthResult{UptimeMs: 42} //nolint:exhaustruct_v5 // no containerd
		pc.calls.Health = answer[guestv1.HealthParams](healthy)
		pc.calls.Exec, pc.calls.Signal = pc.exec, pc.signal
		pc.guest, pc.conn = pc.connect(t)
		backend := commands{pc.guest, missing{nil}}
		pc.router, _ = control.NewRouter(backend, slog.New(slog.DiscardHandler))

		test(t, pc)
	})
}

func (c *computer) signal(_ context.Context, params guestv1.SignalParams) (struct{}, error) {
	if proc := c.runs[*params.TaskId]; proc != nil {
		proc.signal <- params.Signal
	}

	return struct{}{}, nil
}

func (c *computer) exec(_ context.Context, params guestv1.ExecParams) (guestv1.ExecResult, error) {
	time.Sleep(c.before)

	program, result := params.Command.Args[0], guestv1.ExecResult{ExecId: params.Id, Started: true}
	if program == "none" {
		err := errors.New("no \x1b[2Jprogram") //nolint:err113 // any error

		return result, &hostconn.CallError{Code: guestv1.ErrorCodeNotFound, Reason: "none", Err: err}
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	log, err := tasklog.Create(c.t.TempDir(), params.Id)
	if err != nil || log == nil || c.runs[params.Id] != nil {
		panic(fmt.Sprint(params.Id, " ran twice, or has no log: ", err))
	}

	output, _ := log.Attach(0)
	input, writer := io.Pipe()
	proc := &process{writer, input, log, make(chan guestv1.SignalName, 2), make(chan struct{})}
	c.runs[params.Id] = proc

	context.AfterFunc(c.t.Context(), func() { _ = input.Close(); proc.signal <- "KILL" })

	go func() {
		proc.run(program)
		_ = input.Close()

		close(proc.ended)
		log.Close()
	}()

	if program == "deaf" { // It never opens the stream of its input.
		params.Tunnel.InputId = control.TunnelIDs().InputId
	}

	go func() {
		time.Sleep(c.after)

		task := &hostconn.Task{Process: proc, Output: output}
		c.streams <- c.conn.ServeExec(c.t.Context(), params.Id, *params.Tunnel, task)
	}()

	return result, nil
}

// call sends one request. The end of ctx is a client that leaves.
func (c *computer) call(
	ctx context.Context, method string, params, result any,
) (*control.Stream, error) {
	near, far := net.Pipe()

	go c.router.Serve(ctx, far)

	err := control.Call(ctx, near, method, params, result)

	return control.NewStream(near), err
}

func params(id string) guestv1.ExecParams {
	program, _, _ := strings.Cut(id, "-")

	return guestv1.ExecParams{ //nolint:exhaustruct_v5 // the required ones
		Id: id, Command: guestv1.Command{Args: []string{program}}, Tunnel: control.TunnelIDs(),
	}
}

func (c *computer) start(id string) *control.Stream {
	stream, err := c.call(c.t.Context(), "exec", params(id), nil)
	if err != nil {
		panic(err)
	}

	return stream
}

// read returns the output, its length, the error output, the exit code, and the
// error.
func read(stream *control.Stream) string {
	var out, errs bytes.Buffer

	code, err := stream.Copy(&out, &errs)
	_ = stream.Close()

	return fmt.Sprintf("%.9q %d %q %d %v", out.String(), out.Len(), errs.String(), code, err)
}

// cat runs a command that sends its input back.
func (c *computer) cat(id string) string {
	stream := c.start(id)
	_ = stream.Resize(guestv1.TtySize{Width: 80, Height: 24})
	_, _ = stream.Write([]byte("abc"))
	_ = stream.CloseWrite()

	return read(stream)
}

const (
	catted = `"abc" 3 "80x24" 7 <nil>`
	cutOff = ` 0 the connection to the guest was lost, and the command may still be running`
)

func TestCommands(t *testing.T) {
	t.Parallel()

	onComputer(t, func(t *testing.T, pc *computer) {
		var healthy guestv1.HealthResult

		check := func(got, want string) {
			if got != want {
				t.Errorf("got %s, want %s", got, want)
			}
		}
		refused := func(params guestv1.ExecParams, want string) {
			_, err := pc.call(t.Context(), "exec", params, nil)
			check(fmt.Sprint(err), "control error "+want)
		}

		// Nobody reads the output of two commands for an hour.
		first, second := pc.start("big-1"), pc.start("big-2")

		time.Sleep(time.Hour)

		check(pc.cat("cat"), catted)

		stream, id, bare := pc.start("sleep"), "sleep", params("cat-bare")
		//nolint:exhaustruct_v5 // the command alone
		term := guestv1.SignalParams{TaskId: &id, Signal: "TERM"}
		_, err := pc.call(t.Context(), "signal", term, nil)
		_, healthErr := pc.call(t.Context(), "health", struct{}{}, &healthy)

		check(read(stream), `"TERM" 4 "" 7 <nil>`)
		check(fmt.Sprint(healthy.UptimeMs, err, healthErr), "42 <nil> <nil>")
		check(read(pc.start("full")), `"kept" 4 ""`+cutOff)

		zeros := `"` + strings.Repeat(`\x00`, 9) + `" 1048576 "" 7 <nil>`
		check(read(first)+read(second), zeros+zeros)

		bare.Tunnel = nil

		refused(bare, `-32602 invalid_params: "exec needs a tunnel"`)
		refused(params("none"), `-32001 none: "no \x1b[2Jprogram"`)

		// The session ends during a command.
		stream = pc.start("sleep-2")
		_ = pc.conn.Close()

		check(read(stream), `"" 0 ""`+cutOff)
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
		onComputer(t, func(t *testing.T, pc *computer) {
			began, got := time.Now(), make(chan string, 20)
			pc.before, pc.after = test.before, test.after
			pc.until.Store(new(began.Add(test.asleep)))

			for i := range 20 {
				go func() { got <- pc.cat(fmt.Sprint("cat-", i)) }()
			}

			for range 20 {
				if got := <-got; got != test.want {
					t.Error(name, got)
				}
			}

			took := time.Since(began)

			time.Sleep(pause) // until the guest has come late

			if took != test.took || len(pc.runs) != 20 || isOver(pc.guest) {
				t.Errorf("%s: %d after %v: %v", name, len(pc.runs), took, pc.guest.Err())
			}
		})
	}
}

// A client that leaves before the answer stops neither its command, which gets no
// streams, nor the next one.
func TestClientLeaves(t *testing.T) {
	t.Parallel()

	onComputer(t, func(t *testing.T, pc *computer) {
		pc.before = time.Minute

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		_, err := pc.call(ctx, "exec", params("big"), nil)
		next, streams := pc.cat("cat"), <-pc.streams

		if !errors.Is(err, context.DeadlineExceeded) || pc.runs["big"] == nil || next != catted ||
			streams == nil || !strings.Contains(streams.Error(), "status 404") {
			t.Error("left:", err, "next:", next, "streams:", streams)
		}
	})
}

// If the guest never opens the input, a write ends after a minute, and the output
// goes on. The router drops that error, so this asks the Guest itself.
func TestUnopenedInput(t *testing.T) {
	t.Parallel()

	onComputer(t, func(t *testing.T, pc *computer) {
		began := time.Now()

		_, tunnel, _ := pc.guest.Exec(t.Context(), params("deaf"))
		err := tunnel.WriteFrame(shared.Frame{Channel: shared.Input, Payload: []byte("a")})
		took := time.Since(began)
		pc.runs["deaf"].signal <- "TERM"
		frame, readErr := tunnel.ReadFrame()
		_ = tunnel.Close()

		if !errors.Is(err, guestconn.ErrNotOpened) || took != time.Minute || readErr != nil ||
			string(frame.Payload) != "TERM" {
			t.Errorf("after %v: %v, output: %q, %v", took, err, frame.Payload, readErr)
		}
	})
}
