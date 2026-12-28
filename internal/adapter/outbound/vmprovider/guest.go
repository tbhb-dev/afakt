// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

var (
	errUnanswered = errors.New("it's running and doesn't answer, " +
		"so no command was started: try again later")
	errMayHaveRun = errors.New("the command may have run in the workload, " +
		"at least in part, so check what it did before you repeat it")
)

const askAgain = 100 * time.Millisecond // Between two questions to a silent guest.

// notSent is the supervisor's reason for a call that never reached the guest.
const notSent = "not_sent"

// unixNet is the network of a control socket.
const unixNet = "unix"

func randomID() string { return rand.Text() }

func (g *guest) Health(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()

	return g.health(ctx)
}

func (g *guest) health(ctx context.Context) error {
	var params guestv1.HealthParams

	conn, err := g.send(ctx, "health", params)
	if err != nil {
		return err
	}

	return errors.Join(conn.Close())
}

// Await waits up to limit for the guest of a workload from [Provider.Adopt] to
// answer, and never ends it. A question waits for as long as it can, so that a
// silent guest has few of them left when it recovers.
func Await(ctx context.Context, running app.Guest, limit time.Duration) error {
	handle, ok := running.(*guest)
	if !ok {
		return workload.ErrUnsupported
	}

	return handle.answers(ctx, limit, handle.health)
}

// answers asks until the guest answers. The guest's error is an answer too: the
// next call says what's wrong. A supervisor that hangs up gets no second question.
func (g *guest) answers(
	ctx context.Context, limit time.Duration, ask func(context.Context) error,
) error {
	wait, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	for {
		err := ask(wait)
		answer, answered := errors.AsType[*control.Error](err)

		switch {
		case err == nil:
			return nil
		case g.exited(askAgain):
			return g.explain(ctx, workload.ErrStopped)
		case wait.Err() != nil:
			return errors.Join(cmp.Or(ctx.Err(), errUnanswered))
		case answered && !fromSupervisor(answer):
			return nil
		case errors.Is(err, control.ErrNoReply):
			err = g.explain(ctx, err)
			if errors.Is(err, workload.ErrStopped) {
				return err
			}

			record, _ := readBoot(g.dir)

			return fmt.Errorf("%w: it may be from another version of afakt: "+
				"run 'afakt workload delete --local %s' to delete it and its data",
				err, record.Spec.Labels[idLabel])
		}
	}
}

// fromSupervisor reports whether the supervisor answered in place of a guest that
// didn't get the question or didn't answer it in time.
func fromSupervisor(answer *control.Error) bool {
	return answer.Code == guestv1.ErrorCodeDeadlineExceeded || answer.Data.Reason == notSent
}

// Start starts a command. If ctx ends before Start has returned, Start kills the
// command, which takes up to a second. Later, the end of ctx only gives up the
// command's streams, and the command goes on.
//
//nolint:ireturn // Guest.Start returns the process port.
func (g *guest) Start(
	ctx context.Context, cmd workload.Command, out, stderr io.Writer,
) (app.Process, error) {
	var params guestv1.ExecParams

	params.Id, params.Container = randomID(), new(mainName)
	params.Command.Args, params.Command.Env = cmd.Args, &cmd.Env
	params.Tty, params.Tunnel = &cmd.TTY, control.TunnelIDs()

	if cmd.Dir != "" {
		params.Command.Dir = &cmd.Dir
	}

	if cmd.Size != nil {
		params.TtySize = new(ttySize(*cmd.Size))
	}

	proc := g.newTask()
	proc.tty, proc.target.TaskId = cmd.TTY, &params.Id

	err := proc.open(ctx, "exec", params, out, stderr)

	if ctx.Err() != nil {
		if err == nil || errors.Is(err, errMayHaveRun) {
			proc.abandon(ctx)
		}

		return nil, errors.Join(ctx.Err())
	}

	if err != nil {
		return nil, err
	}

	return proc, nil
}

// mayHaveRun reports whether an error of [guest.send] leaves open whether the
// guest ran the request. Only a refusal or a request that never left proves it
// didn't.
func mayHaveRun(err error) bool {
	if answer, ok := errors.AsType[*control.Error](err); ok {
		if answer.Code == guestv1.ErrorCodeUnavailable &&
			(answer.Data.Reason == notSent || answer.Data.Reason == "shutting_down") {
			return false
		}

		switch answer.Code {
		case guestv1.ErrorCodeInvalidRequest, guestv1.ErrorCodeMethodNotFound,
			guestv1.ErrorCodeInvalidParams, guestv1.ErrorCodeNotFound,
			guestv1.ErrorCodeAlreadyExists, guestv1.ErrorCodeFailedPrecondition,
			guestv1.ErrorCodeResourceExhausted:
			return false
		case guestv1.ErrorCodeParseError, guestv1.ErrorCodeInternal,
			guestv1.ErrorCodeCancelled, guestv1.ErrorCodeDeadlineExceeded,
			guestv1.ErrorCodeUnavailable:
			return true
		default:
			return true
		}
	}

	return !errors.Is(err, control.ErrNotSent) &&
		!errors.Is(err, errRefused) &&
		!errors.Is(err, workload.ErrStopped)
}

func (g *guest) Exec(
	ctx context.Context,
	cmd workload.Command,
	src io.Reader,
	out, stderr io.Writer,
) (workload.Exit, error) {
	proc, err := g.Start(ctx, cmd, out, stderr)
	if err != nil {
		return workload.Exit{}, errors.Join(err)
	}

	stdin := proc.Stdin()
	if src != nil {
		_, err = io.Copy(stdin, src)
		if err != nil {
			return workload.Exit{}, errors.Join(err)
		}
	}

	_ = stdin.Close()

	exit, err := proc.Wait()

	return exit, errors.Join(err)
}

// mainName is the name of a workload's container, and of its main process's task.
const mainName = "main"

// task is a command in a workload's container, or its main process, over a
// connection to its supervisor.
type task struct {
	g      *guest
	target guestv1.SignalParams // What Signal reaches.
	tty    bool
	stream *control.Stream
	done   chan struct{}
	exit   workload.Exit
	err    error
}

// send makes one request to the supervisor's router, once, and returns its
// connection. After exec and attach, that has the task's streams.
func (g *guest) send(ctx context.Context, method string, params any) (net.Conn, error) {
	conn, err := g.connect(ctx, control.CommandOp)
	if err != nil {
		return nil, err
	}

	err = control.Call(ctx, conn, method, params, nil)
	if err != nil {
		_ = conn.Close()

		return nil, errors.Join(err)
	}

	return conn, nil
}

func (g *guest) newTask() *task {
	proc := new(task)
	proc.g, proc.done = g, make(chan struct{})

	return proc
}

func (t *task) Stdin() io.WriteCloser { return taskInput{t} }

func (t *task) Wait() (workload.Exit, error) {
	<-t.done

	return t.exit, t.err
}

func (t *task) Signal(sig workload.Signal) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	return t.signal(ctx, sig)
}

// Resize goes between the parts of a long write to the task's input.
func (t *task) Resize(size workload.TerminalSize) error {
	if !t.tty {
		return workload.ErrUnsupported
	}

	return errors.Join(t.stream.Resize(ttySize(size)))
}

// abandon kills a command that may be starting, within a second. The guest's signal
// waits for the start. It can also overtake the request, and then finds no task. The
// supervisor gives up a request in less than askAgain after its client has gone, so
// the second signal finds the command, or there's none. ctx can have ended.
func (t *task) abandon(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()

	err := t.signal(ctx, workload.Kill)

	answer, ok := errors.AsType[*control.Error](err)
	if ok && answer.Data.Reason == "no_such_task" {
		select {
		case <-ctx.Done():
		case <-time.After(askAgain):
			_ = t.signal(ctx, workload.Kill)
		}
	}
}

func (t *task) signal(ctx context.Context, sig workload.Signal) error {
	params := t.target
	params.Signal = guestv1.SignalName(sig)

	conn, err := t.g.send(ctx, "signal", params)
	if err != nil {
		return err
	}

	return errors.Join(conn.Close())
}

func ttySize(size workload.TerminalSize) guestv1.TtySize {
	return guestv1.TtySize{Height: int(size.Rows), Width: int(size.Columns)}
}

// open sends the request that opens the task's streams, and copies the output
// until the task has ended.
func (t *task) open(
	ctx context.Context, method string, params any, out, stderr io.Writer,
) error {
	conn, err := t.g.send(ctx, method, params)
	if err != nil {
		if !mayHaveRun(err) {
			return t.g.explain(ctx, err)
		}

		explained := t.g.explain(ctx, err)

		answer, ok := errors.AsType[*control.Error](err)
		if ok && answer.Code == guestv1.ErrorCodeInternal {
			return fmt.Errorf("%w: the workload's system disk may be full: %w",
				errMayHaveRun, explained)
		}

		return fmt.Errorf("%w: %w", errMayHaveRun, explained)
	}

	t.stream = control.NewStream(conn)
	// If ctx has ended since the answer, this closes the stream at once.
	stop := context.AfterFunc(ctx, func() { _ = t.stream.Close() })

	go func() {
		defer close(t.done)
		defer func() { stop(); _ = t.stream.Close() }()

		code, err := t.stream.Copy(out, stderr)
		t.end(ctx, code, err)
	}()

	return nil
}

// end keeps an exit code that has arrived, whatever else has ended. Without one,
// it says why.
func (t *task) end(ctx context.Context, code int, err error) {
	switch {
	case err == nil:
		t.exit.Code = code
	case t.g.stops.Load() > 0:
		t.exit.Code = 137
	case ctx.Err() != nil:
		t.err = fmt.Errorf("the command's streams were given up: %w", ctx.Err())
	case errors.Is(err, control.ErrLost):
		t.err = t.g.explain(ctx, err)
	default:
		t.err = errors.Join(err)
	}
}

// taskInput is a task's input. It has one caller at a time.
type taskInput struct{ *task }

func (i taskInput) Write(data []byte) (int, error) {
	count, err := i.stream.Write(data)

	return count, errors.Join(err)
}

// Close ends the input. A terminal's input ends only with its command.
func (i taskInput) Close() error {
	if i.tty {
		return nil
	}

	return errors.Join(i.stream.CloseWrite())
}

func (g *guest) Done() <-chan struct{} { return g.done }

// ready waits for the first answer of the supervisor. A command of create can end
// before that, and the supervisor with it. Then the launch has worked, too.
func (g *guest) ready(ctx context.Context, limit time.Duration) error {
	timeout := time.NewTimer(limit)
	defer timeout.Stop()

	for {
		if g.Health(ctx) == nil {
			return nil
		}

		select {
		case <-g.done:
			if g.keepsFiles() {
				return nil
			}

			return g.failed(workload.ErrStopped)
		case <-ctx.Done():
			_ = g.Kill(context.WithoutCancel(ctx))

			return errors.Join(ctx.Err())
		case <-timeout.C:
			_ = g.Kill(context.WithoutCancel(ctx))

			if g.exited(0) {
				return g.failed(context.DeadlineExceeded)
			}

			return context.DeadlineExceeded
		case <-time.After(retryDelay):
		}
	}
}

//nolint:forbidigo // A local socket. ctx ends the dial and control.Call, and ask has a limit. The first write has none.
func (g *guest) connect(ctx context.Context, operation byte) (net.Conn, error) {
	if len(g.key) != control.KeySize {
		return nil, workload.ErrStopped
	}

	select {
	case <-g.done:
		return nil, workload.ErrStopped
	default:
	}

	path := cmp.Or(g.socket, filepath.Join(g.dir, "control"))

	conn, err := new(net.Dialer).DialContext(ctx, unixNet, path)
	if err != nil {
		// Only a free owner lock, which closes done, means gone. A live
		// supervisor that doesn't listen is silent.
		return nil, errors.Join(workload.ErrStopped, errUnheard)
	}

	if g.dialed != nil {
		g.dialed()
	}

	request := make([]byte, control.KeySize+1)
	copy(request, g.key)
	request[control.KeySize] = operation

	_, err = conn.Write(request)
	if err != nil {
		_ = conn.Close()

		// The supervisor closed or reset the connection, which refuses the request.
		return nil, errors.Join(errRefused, err)
	}

	return conn, nil
}

// authorize uses only the private host socket. A rejected or unanswered
// request must never fall back to a signal against a managed supervisor.
func (g *guest) authorize(ctx context.Context, operation byte) error {
	conn, err := g.ask(ctx, operation, stopLimit)
	if err != nil {
		if ctx.Err() != nil { // A cancelled launch still ends its guest.
			_ = g.Kill(context.WithoutCancel(ctx))
		}

		return workload.ErrStopped
	}

	return errors.Join(conn.Close())
}

// ask sends one operation. The supervisor has until limit to accept it.
func (g *guest) ask(ctx context.Context, kind byte, limit time.Duration) (net.Conn, error) {
	opcode := kind
	if g.owner.Generation != 0 {
		opcode = 'F'
	}

	conn, err := g.connect(ctx, opcode)
	if err != nil {
		return nil, err
	}

	_ = conn.SetDeadline(time.Now().Add(limit))

	if g.owner.Generation != 0 {
		_, err = conn.Write([]byte{kind})
		if err == nil {
			err = json.NewEncoder(conn).Encode(g.owner)
		}
	}

	var ack [1]byte
	if err == nil {
		_, err = io.ReadFull(conn, ack[:])
	}

	if !errors.Is(err, os.ErrDeadlineExceeded) && (err != nil || ack[0] != kind) {
		err = errRefused
	}

	if err != nil {
		_ = conn.Close()

		return nil, err
	}

	return conn, nil
}
