// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/wire/guestrules"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	execPrefix, tunnelHeader, exitGrace = "/v1/execs/", "Afakt-Tunnel", time.Second
	// openTimeout is how long the guest may take to open a command's streams
	// after its answer. A guest that pauses for longer then loses the command's
	// output, and keeps the session.
	openTimeout = time.Minute
)

var (
	// ErrExecClosed is returned by Exec.ReadFrame after Close.
	ErrExecClosed = errors.New("command tunnel closed")
	// ErrNotOpened is a stream of a command that the guest didn't open in time.
	ErrNotOpened = errors.New("guest didn't open the command's stream in time")
	errAfterExit = errors.New("data after exit status")
)

type tunnelEntry struct {
	path  string
	input bool // the stream of the command's input
	exec  *Exec
	limit *time.Timer // for opening it, once the call is answered
}

type execRegistry struct {
	mu      sync.Mutex
	tunnels map[string]*tunnelEntry
}

// claim takes the stream with this ID and path, which the guest can open once.
// It returns nil for any other.
func (r *execRegistry) claim(id, path string) *tunnelEntry {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry, ok := r.tunnels[id]
	if !ok || entry.path != path {
		return nil
	}

	r.drop(id, entry)

	return entry
}

// expire refuses the stream with this ID from now on. It reports false if the
// guest couldn't open it anymore already.
func (r *execRegistry) expire(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry, ok := r.tunnels[id]
	if ok {
		r.drop(id, entry)
	}

	return ok
}

func (r *execRegistry) drop(id string, entry *tunnelEntry) {
	delete(r.tunnels, id)

	if entry.limit != nil {
		entry.limit.Stop()
	}
}

// awaitStreams starts the time that the guest has to open each stream in the
// params of a call that it answered, which it hasn't opened yet.
func (c *Control) awaitStreams(params any) {
	var tunnel *guestv1.ExecTunnel

	switch params := params.(type) {
	case guestv1.ExecParams:
		tunnel = params.Tunnel
	case guestv1.ContainerStartParams:
		tunnel = params.Tunnel
	case guestv1.AttachParams:
		tunnel = &params.Tunnel
	}

	if tunnel == nil {
		return
	}

	c.execs.mu.Lock()
	defer c.execs.mu.Unlock()

	for _, id := range []string{tunnel.Id, tunnel.InputId} {
		if entry, ok := c.execs.tunnels[id]; ok {
			entry.limit = time.AfterFunc(openTimeout, func() { entry.exec.expire(id, entry.input) })
		}
	}
}

// ExecFrame is one frame from a command's output stream.
type ExecFrame struct {
	Channel shared.Channel
	Data    []byte
	Status  guestv1.ExecStatus
	err     error
}

// Exec holds the host's end of one command's two streams: ReadFrame reads its
// output, and Write, CloseWrite and Resize go to its input. Both directions can
// be used at the same time.
type Exec struct {
	Tunnel  guestv1.ExecTunnel
	execs   *execRegistry
	session <-chan struct{}
	frames  chan ExecFrame
	// kept gets what reads the frames that were left when the session ended,
	// before stopped closes. ReadFrame alone uses late, where it puts that.
	kept    chan func() (ExecFrame, error)
	late    func() (ExecFrame, error)
	stopped chan struct{}
	stopDo  sync.Once
	stopErr atomic.Pointer[error]

	input       chan inputFrame // to the input stream
	inputDone   chan struct{}
	inputEnd    sync.Once
	inputWhy    error      // set before inputDone closes
	writing     sync.Mutex // keeps the end of input behind the input
	inputClosed bool       // guarded by writing
}

// OpenExec reserves the tunnel IDs for the streams of taskID's output and input.
func (c *Control) OpenExec(taskID string) *Exec {
	tunnel := guestv1.ExecTunnel{Id: newID("t"), InputId: newID("t"), Offset: nil}
	exec := &Exec{ //nolint:exhaustruct_v5 // locks and atomic start at zero
		Tunnel: tunnel, execs: c.execs, session: c.done,
		frames: make(chan ExecFrame), kept: make(chan func() (ExecFrame, error), 1),
		stopped: make(chan struct{}), input: make(chan inputFrame), inputDone: make(chan struct{}),
	}
	path := execPrefix + taskID

	c.execs.mu.Lock()
	//nolint:exhaustruct_v5 // starts waiting
	c.execs.tunnels[tunnel.Id] = &tunnelEntry{path: path, exec: exec}
	//nolint:exhaustruct_v5 // starts waiting
	c.execs.tunnels[tunnel.InputId] = &tunnelEntry{path: path, exec: exec, input: true}
	c.execs.mu.Unlock()

	return exec
}

// ReadFrame returns the next output frame, or io.EOF only after exit and EOF. It
// has one caller at a time. When the session ends, everything that has arrived
// from the command is delivered before the error, always. So a slow reader still
// gets an exit status that was waiting for it.
func (e *Exec) ReadFrame() (ExecFrame, error) {
	if e.late != nil {
		return e.late()
	}

	select {
	case frame := <-e.frames:
		return frame, frame.err
	case <-e.stopped:
	case <-e.session:
		// A stream that's open stops by itself, after it has kept what's left.
		if e.execs.expire(e.Tunnel.Id) {
			e.stop(ErrSessionEnded)
		}

		<-e.stopped
	}

	select {
	case e.late = <-e.kept:
		return e.late()
	default:
		return ExecFrame{}, *e.stopErr.Load()
	}
}

// Close detaches both streams and expires their IDs if not yet opened. The
// command goes on, and its input stays open.
func (e *Exec) Close() error {
	e.stop(ErrExecClosed)

	return nil
}

// expire gives up on a stream that the guest hasn't opened. A command goes on
// without its input.
func (e *Exec) expire(id string, input bool) {
	switch {
	case !e.execs.expire(id):
	case input:
		e.endInput(ErrNotOpened)
	default:
		e.stop(ErrNotOpened)
	}
}

func (e *Exec) stop(err error) {
	e.stopDo.Do(func() {
		e.stopErr.Store(&err)
		close(e.stopped)
		e.endInput(err)
		e.execs.expire(e.Tunnel.Id)
		e.execs.expire(e.Tunnel.InputId)
	})
}

func (s *session) execStream(writer http.ResponseWriter, request *http.Request) {
	entry := s.execs.claim(request.Header.Get(tunnelHeader), request.URL.Path)
	if entry == nil {
		refuse(writer, http.StatusNotFound)

		return
	}

	if entry.input {
		inputStream(writer, request, entry.exec)

		return
	}

	exec, end := entry.exec, make(chan struct{})
	defer exec.stop(ErrLost) // unless there's a reason already
	defer close(end)

	writer.WriteHeader(http.StatusOK)

	if http.NewResponseController(writer).Flush() != nil {
		return
	}

	go func() {
		select {
		case <-exec.stopped:
			_ = request.Body.Close()
		case <-end:
		}
	}()

	if !s.readExec(request.Body, exec) {
		panic(http.ErrAbortHandler)
	}
}

func (s *session) readExec(body io.ReadCloser, exec *Exec) bool {
	send := func(frame ExecFrame) bool {
		select {
		case exec.frames <- frame:
			return true
		case <-exec.stopped:
		case <-s.closed:
			exec.kept <- s.keep(frame, body)
		}

		return false
	}

	for {
		frame, exited, err := s.nextExec(body)
		if errors.Is(err, ErrViolation) {
			exec.stop(ErrViolation) // first, so that a waiting reader gets this reason
			s.end(err)

			return false
		}

		if err != nil {
			send(ExecFrame{err: err}) //nolint:exhaustruct_v5 // error only

			return false
		}

		exec.endInputAtExit(exited) // before ReadFrame returns the status

		if !send(frame) {
			return false
		}

		if exited {
			return s.waitExitEOF(body, exec)
		}
	}
}

// keep reads what else has arrived on a command's stream whose session has ended.
// The stream's window bounds that. It returns what gives a slow reader first
// frame, then the rest, and then an error each time.
func (s *session) keep(frame ExecFrame, body io.Reader) func() (ExecFrame, error) {
	data, err := io.ReadAll(body)
	rest, end := bytes.NewReader(data), io.EOF

	if err != nil {
		end = ErrSessionEnded
	}

	return func() (ExecFrame, error) {
		next := frame

		switch {
		case next.err != nil:
		case next.Status.Type == guestv1.ExecStatusTypeExit:
			frame = ExecFrame{err: end} //nolint:exhaustruct_v5 // error only
		default:
			frame, _, frame.err = s.nextExec(rest)
		}

		return next, next.err
	}
}

// nextExec reads one frame. An error that wraps ErrViolation says that the guest
// broke the protocol. Any other one can happen to an honest guest.
func (s *session) nextExec(body io.Reader) (ExecFrame, bool, error) {
	var (
		frame  ExecFrame
		exited bool
	)

	raw, err := shared.ReadOutput(body)
	broken := errors.Is(err, shared.ErrMalformed)

	if err == nil {
		frame, exited, err = decodeExec(s.server.checker, raw)
		broken = err != nil
	}

	switch {
	case broken:
		err = fmt.Errorf("%w: %w", ErrViolation, cut{err})
	case errors.Is(err, io.EOF):
		err = fmt.Errorf("%w: missing exit status", ErrLost)
	}

	return frame, exited, err
}

func (s *session) waitExitEOF(body io.ReadCloser, exec *Exec) bool {
	timer := time.AfterFunc(exitGrace, func() { _ = body.Close() })
	defer timer.Stop()

	var one [1]byte

	n, err := io.ReadAtLeast(body, one[:], 1)
	if n > 0 {
		exec.stop(ErrViolation)
		s.end(fmt.Errorf("%w: %w", ErrViolation, errAfterExit))

		return false
	}

	if !errors.Is(err, io.EOF) {
		return false
	}

	exec.stop(io.EOF)

	return true
}

func decodeExec(checker *wirecheck.Checker, raw shared.Frame) (ExecFrame, bool, error) {
	if raw.Channel != shared.Status {
		//nolint:exhaustruct_v5 // data only
		return ExecFrame{Channel: raw.Channel, Data: raw.Payload}, false, nil
	}

	status, err := wirecheck.Decode[guestv1.ExecStatus](checker, "ExecStatus", raw.Payload)
	if err == nil {
		err = guestrules.ExecStatus(status)
	}

	if err != nil {
		return ExecFrame{}, false, err //nolint:wrapcheck // caller adds context
	}

	return ExecFrame{Channel: raw.Channel, Status: status}, //nolint:exhaustruct_v5 // status only
		status.Type == guestv1.ExecStatusTypeExit, nil
}
