// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

var (
	errGit            = errors.New("git diff failed")
	errWorkspaceOwner = errors.New("workspace owner was not set")
)

const (
	chunkSize  = 32768
	retryAsked = 100 * time.Millisecond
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
	if err == nil && exit.Code != 0 {
		err = errWorkspaceOwner
	}

	return errors.Join(err)
}

type stream struct {
	net.Conn

	cancel func() bool
	buf    bytes.Buffer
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

//nolint:cyclop // Decode one case per guest event kind.
func readOutput(conn io.Reader, out, stderr io.Writer) (workload.Exit, error) {
	var exit workload.Exit

	for {
		frame, err := rpc.Read(conn)
		if err != nil {
			return exit, errors.Join(err)
		}

		switch frame.Kind {
		case "exit":
			exit.Code, err = strconv.Atoi(string(frame.Data))

			return exit, errors.Join(err)
		case doneFrame:
			return exit, nil
		case "error":
			if string(frame.Data) == workload.ErrArchiveTooLarge.Error() {
				return exit, workload.ErrArchiveTooLarge
			}

			return exit, errors.Join(workload.Error(frame.Data))
		case "stdout", "archive":
			_, err = out.Write(frame.Data)
		case "stderr":
			_, err = stderr.Write(frame.Data)
		default:
			return exit, workload.ErrUnsupported
		}

		if err != nil {
			return exit, errors.Join(err)
		}
	}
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

var errSilent = errors.New("the workload is running and doesn't answer: " +
	"it's paused, or busy with other calls")

// Await waits up to limit for the guest of a workload from [Provider.Adopt] to
// answer, and never ends it. One call waits for the whole limit, so that a
// paused guest gets few of them.
func Await(ctx context.Context, running port.Guest, limit time.Duration) error {
	handle, ok := running.(*guest)
	if !ok {
		return workload.ErrUnsupported
	}

	wait, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	for {
		var req rpc.Request

		if handle.request(wait, "Health", req, io.Discard) == nil {
			return nil
		}

		// The guest closes a call that it has no room for, so ask again.
		if handle.exited(retryAsked) {
			return workload.ErrStopped
		}

		if wait.Err() != nil {
			return errors.Join(ctx.Err(), errSilent)
		}
	}
}

func (g *guest) ExtractArchive(ctx context.Context, count int64, dest io.Writer) error {
	var req rpc.Request

	req.Limit = count

	return g.request(ctx, "ExtractChanges", req, dest)
}

func (g *guest) ExtractGit(ctx context.Context, ref string, dest io.Writer) error {
	exit, err := g.Exec(
		ctx,
		workload.Command{
			TTY: false, Size: nil, Env: nil, Dir: "",
			Args: []string{
				"git",
				"-C",
				"/workspace",
				"diff",
				"--binary",
				"--end-of-options",
				ref,
				"--",
			},
		},
		nil,
		dest,
		io.Discard,
	)
	if err == nil && exit.Code != 0 {
		return errGit
	}

	return errors.Join(err)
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

func (s *stream) Read(data []byte) (int, error) {
	for s.buf.Len() == 0 {
		frame, err := rpc.Read(s.Conn)
		if err != nil {
			return 0, errors.Join(err)
		}

		switch frame.Kind {
		case doneFrame:
			return 0, io.EOF
		case "stdout":
			s.buf.Write(frame.Data)
		default:
			return 0, errors.Join(workload.Error(frame.Data))
		}
	}

	count, err := s.buf.Read(data)

	return count, errors.Join(err)
}

func (g *guest) Dial(ctx context.Context, portNumber uint16) (net.Conn, error) {
	var req rpc.Request

	req.Port = portNumber

	return g.call(ctx, "DialPort", req)
}

func (g *guest) WatchPorts(ctx context.Context) (<-chan workload.PortEvent, error) {
	var req rpc.Request

	conn, err := g.call(ctx, "WatchPorts", req)
	if err != nil {
		return nil, errors.Join(err)
	}

	data, err := os.ReadFile(filepath.Join(g.dir, "internal"))
	if err != nil {
		_ = conn.Close()

		return nil, errors.Join(err)
	}

	internal := strings.Fields(string(data))

	events := make(chan workload.PortEvent)
	go g.forwardPorts(ctx, conn, events, internal)

	return events, nil
}

func (g *guest) forwardPorts(
	ctx context.Context,
	conn *stream,
	events chan<- workload.PortEvent,
	internal []string,
) {
	defer close(events)
	defer func() { _ = conn.Close() }()

	for {
		frame, err := rpc.Read(conn.Conn)
		if err != nil {
			return
		}

		if slices.Contains(internal, strconv.FormatUint(frame.Offset, 10)) {
			continue
		}

		event := portChange(frame)
		if event == nil {
			return
		}

		select {
		case events <- event:
		case <-ctx.Done():
			return
		case <-g.done:
			return
		}
	}
}

type process struct {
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
func (proc *process) Stdin() io.WriteCloser { return input{proc.conn} }
func (proc *process) Wait() (workload.Exit, error) {
	<-proc.done

	return proc.exit, proc.err
}

func (proc *process) Signal(sig workload.Signal) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	// The exec stream opens before ctr has registered the process.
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

// unregistered reports whether ctr has yet to create the signaled process.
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
		return nil, errors.Join(err)
	}

	proc := &process{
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

//nolint:ireturn // PortEvent is the domain event union.
func portChange(frame rpc.Frame) workload.PortEvent {
	const maxPort = 65535
	if frame.Offset > maxPort {
		return nil
	}

	switch frame.Kind {
	case "listening":
		return workload.PortListening{Port: uint16(frame.Offset)}
	case "closed":
		return workload.PortClosed{Port: uint16(frame.Offset)}
	default:
		return nil
	}
}
