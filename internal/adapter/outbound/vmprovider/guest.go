// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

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
	"strings"
	"sync"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

var (
	errWorkspaceOwner = errors.New("workspace owner was not set")
	errUnanswered     = errors.New("it's running and doesn't answer, " +
		"so no command was started: try again later")
)

const (
	chunkSize = 32768
	askAgain  = 100 * time.Millisecond // Between two questions to a silent guest.
	// The guest closes a call that it has no room for within this. A supervisor
	// drops one that the guest hasn't taken later than this.
	refusalLimit = time.Second
	lateClock    = time.Second // A guest that takes this long gets the time again.
)

func randomID() string { return rand.Text() }

// ownWorkspace gives a local workload's workspace to the user that runs its
// commands. A managed workload's owner is set by the worker. Each boot does it,
// so it also covers a disk that was formatted earlier. Only the top folder
// changes, never what's in it.
func (b boot) ownWorkspace(session rpc.Session) error {
	if b.Managed {
		return nil
	}

	var req rpc.Request

	req.ID, req.Root = "own-workspace", true
	req.Command.Args = []string{"chown", "1000:1000", "/workspace"}

	conn, err := session.Call("Exec", req, time.Minute)
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = conn.Close() }()

	exit, err := readOutput(conn, io.Discard, io.Discard)
	if err != nil { // It can have the guest's text in it.
		answer := rpc.Frame{Offset: 0, Kind: "error", Data: []byte(err.Error())}

		return fmt.Errorf("%w: %s", errWorkspaceOwner, answer.Reason())
	}

	if exit.Code != 0 {
		return errWorkspaceOwner
	}

	return nil
}

// syncClock sets the guest's clock with set. The time is old by the moment a late
// guest sets it, so that guest gets the newer time once. Two calls never run at
// the same time, because the older time could then win.
func syncClock(set func(now int64) error) error {
	for range 2 {
		sent := time.Now()

		err := set(sent.Unix())
		if err != nil || time.Since(sent) < lateClock {
			return err
		}
	}

	return nil
}

type stream struct {
	net.Conn

	cancel func() bool
	mu     sync.Mutex
}

func (s *stream) Close() error {
	s.cancel()

	return errors.Join(s.Conn.Close())
}

func (g *guest) call(ctx context.Context, operation string, req rpc.Request) (*stream, error) {
	conn, err := g.connect(ctx, 'R')
	if err != nil {
		return nil, errors.Join(err)
	}

	channel := new(stream)
	channel.Conn = conn
	channel.cancel = context.AfterFunc(ctx, func() { _ = conn.Close() })

	//nolint:musttag // Command has the shared workload schema.
	data, err := json.Marshal(
		req,
	)
	if err == nil {
		err = rpc.Send(conn, rpc.Frame{Offset: 0, Kind: "v1/" + operation, Data: data})
	}

	if err != nil {
		_ = channel.Close()

		return nil, errors.Join(err)
	}

	return channel, nil
}

func (g *guest) request(
	ctx context.Context,
	operation string,
	req rpc.Request,
	dest io.Writer,
) error {
	conn, err := g.call(ctx, operation, req)
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = conn.Close() }()

	_, err = readOutput(conn.Conn, dest, io.Discard)

	return errors.Join(err)
}

func (g *guest) Health(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()

	var req rpc.Request

	return g.request(ctx, "Health", req, io.Discard)
}

// Await waits up to limit for the guest of a workload from [Provider.Adopt] to
// answer, and never ends it. A question waits for as long as it can, so that a
// silent guest has few of them left when it recovers.
func Await(ctx context.Context, running port.Guest, limit time.Duration) error {
	handle, ok := running.(*guest)
	if !ok {
		return workload.ErrUnsupported
	}

	return handle.answers(ctx, limit, func(wait context.Context) error {
		var req rpc.Request

		return handle.request(wait, "Health", req, io.Discard)
	})
}

// answers asks until the guest answers. A refusal is an answer too: the guest
// already runs all the calls that it can, and the next call says so.
func (g *guest) answers(
	ctx context.Context, limit time.Duration, ask func(context.Context) error,
) error {
	wait, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	for {
		asked := time.Now()
		err := ask(wait)
		refused := errors.Is(err, errCut) && time.Since(asked) < refusalLimit

		switch {
		case err == nil:
			return nil
		case g.exited(askAgain):
			return g.explain(ctx, workload.ErrStopped)
		case wait.Err() != nil:
			return errors.Join(cmp.Or(ctx.Err(), errUnanswered))
		case refused:
			return nil
		}
	}
}

func (s *stream) Write(data []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	count := 0

	for len(data) > 0 {
		size := min(len(data), chunkSize)

		err := rpc.Send(s.Conn, rpc.Frame{Offset: 0, Kind: "stdin", Data: data[:size]})
		if err != nil {
			return count, errors.Join(err)
		}

		count += size
		data = data[size:]
	}

	return count, nil
}

type guestProcess struct {
	g      *guest
	execID string
	conn   *stream
	done   chan struct{}
	exit   workload.Exit
	err    error
}
type input struct{ *stream }

func (i input) Close() error {
	i.mu.Lock()
	defer i.mu.Unlock()

	return errors.Join(rpc.Send(i.Conn, rpc.Frame{Offset: 0, Kind: "eof", Data: nil}))
}
func (proc *guestProcess) Stdin() io.WriteCloser { return input{proc.conn} }
func (proc *guestProcess) Wait() (workload.Exit, error) {
	<-proc.done

	return proc.exit, proc.err
}

func (proc *guestProcess) Signal(sig workload.Signal) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	// The exec stream opens before containerd has registered the process.
	for {
		var req rpc.Request

		req.ID, req.Signal = proc.execID, sig

		err := proc.g.request(ctx, "Signal", req, io.Discard)
		if err == nil || !unregistered(err) {
			return errors.Join(err)
		}

		select {
		case <-proc.done:
			return errors.Join(err)
		case <-ctx.Done():
			return errors.Join(ctx.Err())
		case <-time.After(retryDelay):
		}
	}
}

// unregistered reports whether containerd has yet to create the signaled process.
func unregistered(err error) bool {
	return strings.Contains(err.Error(), "process does not exist") ||
		strings.Contains(err.Error(), "process not created")
}

//nolint:ireturn // Guest.Start returns the process port.
func (g *guest) Start(
	ctx context.Context,
	cmd workload.Command,
	out, stderr io.Writer,
) (port.Process, error) {
	execID := randomID()

	var req rpc.Request

	req.Command, req.ID, req.TTY = cmd, execID, cmd.TTY

	conn, err := g.call(ctx, "Exec", req)
	if err != nil {
		return nil, g.explain(ctx, err)
	}

	proc := &guestProcess{
		exit:   workload.Exit{Code: 0},
		err:    nil,
		g:      g,
		execID: execID,
		conn:   conn,
		done:   make(chan struct{}),
	}
	go func() {
		defer close(proc.done)
		defer func() { _ = conn.Close() }()

		proc.exit, proc.err = readOutput(conn.Conn, out, stderr)
		if proc.err != nil && g.stops.Load() > 0 {
			proc.exit.Code = 137
			proc.err = nil
		}

		if errors.Is(proc.err, errCut) {
			proc.err = g.explain(ctx, proc.err)
		}
	}()

	return proc, nil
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
// connection to a supervisor's [control.Router]. Only tests use it, until a
// supervisor has a router.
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

// exec starts a command. The end of ctx gives up its streams, and the command goes
// on.
func (g *guest) exec(
	ctx context.Context, cmd workload.Command, out, stderr io.Writer,
) (*task, error) {
	var params guestv1.ExecParams

	params.Id, params.Container = randomID(), new(mainName)
	params.Command.Args, params.Command.Env = cmd.Args, &cmd.Env
	params.Tty, params.Tunnel = &cmd.TTY, control.TunnelIDs()

	if cmd.Dir != "" {
		params.Command.Dir = &cmd.Dir
	}

	if cmd.Size != nil {
		params.TtySize = new(guestv1.TtySize)
		params.TtySize.Height, params.TtySize.Width = int(cmd.Size.Rows), int(cmd.Size.Columns)
	}

	proc := new(task)
	proc.g, proc.tty, proc.target.TaskId = g, cmd.TTY, &params.Id

	return proc, proc.open(ctx, "exec", params, out, stderr)
}

// attach starts the main process of a workload that waits for this, and copies
// what it prints. That works once.
func (g *guest) attach(ctx context.Context, out, stderr io.Writer) (*task, error) {
	var params guestv1.AttachParams

	params.TaskId, params.Tunnel = mainName, *control.TunnelIDs()

	proc := new(task)
	proc.g, proc.target.Container = g, new(mainName)

	return proc, proc.open(ctx, "attach", params, out, stderr)
}

func (t *task) Stdin() io.WriteCloser { return taskInput{t} }

func (t *task) Wait() (workload.Exit, error) {
	<-t.done

	return t.exit, t.err
}

func (t *task) Signal(sig workload.Signal) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	params := t.target
	params.Signal = guestv1.SignalName(sig)

	conn, err := t.g.send(ctx, "signal", params)
	if err != nil {
		return err
	}

	return errors.Join(conn.Close())
}

// open sends the request that opens the task's streams, and copies the output
// until the task has ended.
func (t *task) open(
	ctx context.Context, method string, params any, out, stderr io.Writer,
) error {
	conn, err := t.g.send(ctx, method, params)
	if err != nil {
		return t.g.explain(ctx, err)
	}

	t.stream, t.done = control.NewStream(conn), make(chan struct{})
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
