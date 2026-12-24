// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"fmt"
	"io"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

func (s *Session) bind(ctx context.Context) (context.Context, context.CancelFunc) {
	child, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(s.life, cancel)

	return child, func() { stop(); cancel() }
}

// Exec runs a command to completion.
func (s *Session) Exec(
	ctx context.Context,
	cmd workload.Command,
	stdin io.Reader,
	out, stderr io.Writer,
) (workload.Exit, error) {
	s.mu.Lock()
	if !s.running() {
		s.mu.Unlock()

		return workload.Exit{}, workload.ErrStopped
	}

	s.touch()
	s.mu.Unlock()

	child, cancel := s.bind(ctx)
	defer cancel()

	exit, err := s.guest.Exec(child, cmd, stdin, s.track(out), s.track(stderr))

	return exit, errors.Join(err)
}

// Stream identifies a process within one lease generation.
type Stream struct {
	Generation uint64
	Input      io.WriteCloser
	done       chan struct{}
	exit       workload.Exit
	err        error
}

// Wait returns the exit status after output has drained.
func (p *Stream) Wait() (workload.Exit, error) {
	<-p.done

	return p.exit, p.err
}

const errDuplicate workload.Error = "duplicate exec ID"

// Start attaches standard streams and registers the exec ID until exit.
func (s *Session) Start(
	ctx context.Context,
	execID string,
	cmd workload.Command,
	out, stderr io.Writer,
) (*Stream, error) {
	s.mu.Lock()
	if !s.running() {
		s.mu.Unlock()

		return nil, workload.ErrStopped
	}

	if _, ok := s.processes[execID]; ok {
		s.mu.Unlock()

		return nil, errDuplicate
	}

	s.processes[execID] = nil
	s.touch()
	s.mu.Unlock()
	child, cancel := s.bind(ctx)
	proc, err := s.guest.Start(child, cmd, s.track(out), s.track(stderr))
	s.mu.Lock()
	defer s.mu.Unlock()

	if err != nil {
		delete(s.processes, execID)
		cancel()

		return nil, fmt.Errorf("start: %w", err)
	}

	if !s.running() {
		delete(s.processes, execID)
		cancel()

		return nil, workload.ErrStopped
	}

	s.processes[execID] = proc

	stream := s.stream(proc.Stdin())
	go func() {
		defer close(stream.done)
		defer cancel()

		stream.exit, stream.err = proc.Wait()

		s.mu.Lock()
		delete(s.processes, execID)
		s.mu.Unlock()
	}()

	return stream, nil
}

// Signal targets an active exec ID in this generation.
func (s *Session) Signal(execID string, signal workload.Signal) error {
	s.mu.Lock()
	proc := s.processes[execID]
	s.mu.Unlock()

	if proc == nil {
		return workload.ErrStopped
	}

	return errors.Join(proc.Signal(signal))
}

// Checkpoint pushes a WIP ref and optionally streams a bounded archive, then
// ends the guest. It deletes the guest's files only if both worked. Otherwise
// the error says where the work is.
func (s *Session) Checkpoint(
	ctx context.Context,
	publisher port.WIPPublisher,
	ref string,
	archive io.Writer,
	maxBytes int64,
) (err error) {
	s.mu.Lock()
	if !s.running() {
		s.mu.Unlock()

		return workload.ErrStopped
	}

	err = s.transition(ctx, workload.Checkpoint)

	s.mu.Unlock()
	defer func() {
		err = errors.Join(err, s.Terminate(ctx))
		if err != nil && s.kept != "" {
			err = fmt.Errorf("%w: the work is still on the disk %s", err, s.kept)
		}
	}()

	if err != nil {
		return err
	}

	child, cancel := s.bind(ctx)
	defer cancel()

	err = publisher.PushWIP(child, s.guest, ref)
	if err == nil && archive != nil {
		err = s.guest.ExtractArchive(child, maxBytes, archive)
	}

	s.mu.Lock()
	s.stored = err == nil
	s.mu.Unlock()

	return errors.Join(err)
}

// Count stream traffic as activity without letting a quiet shell renew itself.
type activityWriter struct {
	dst     io.Writer
	session *Session
}

func (w activityWriter) Write(data []byte) (int, error) {
	written, err := w.dst.Write(data)
	if written > 0 {
		w.session.mu.Lock()
		if w.session.running() {
			w.session.touch()
		}
		w.session.mu.Unlock()
	}

	return written, err //nolint:wrapcheck // Preserve the writer's error.
}

type trackedInput struct {
	io.Closer
	io.Writer
}

func (s *Session) track(dst io.Writer) io.Writer {
	if dst == nil || s.idleTimeout == 0 {
		return dst
	}

	return activityWriter{dst: dst, session: s}
}

func (s *Session) stream(input io.WriteCloser) *Stream {
	return &Stream{
		err:        nil,
		exit:       workload.Exit{Code: 0},
		Generation: s.lease.Generation,
		Input:      trackedInput{Closer: input, Writer: s.track(input)},
		done:       make(chan struct{}),
	}
}
