// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostconn

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/tasklog"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// openTimeout is how long a host that's paused may take to accept a stream.
const openTimeout = time.Minute

// Process is a started command, or the main process of a container.
type Process interface {
	// ExitCode gives the recorded exit code, even after the exit. A code is 0 to
	// 255. A nil code means that it's lost. The wait respects ctx.
	ExitCode(ctx context.Context) (*int, error)
	// Write passes on input, and waits for a process that reads slowly. It fails
	// once the process has ended, also while it waits.
	Write(input []byte) (int, error)
	// CloseWrite ends the input. It has no effect on a terminal, or if the input
	// has ended already.
	CloseWrite() error
	// Resize sets the size of the terminal. It has no effect without one.
	Resize(ctx context.Context, width, height uint32) error
}

// Task is a process with its log. All its tunnels share one Task, also those of
// a later session.
type Task struct {
	Process Process
	Log     *tasklog.Log

	mu      sync.Mutex // guards the fields of the newest input stream
	replace func()
	written <-chan struct{} // closes after its last write to the process
}

// ServeExec opens a tunnel's two streams, and returns once both have ended.
//
// It sends the output from the requested position and follows the log until it
// closes. The producer closes the log after its last write. Input goes to the
// process until the host ends the stream, a newer tunnel of the task opens its
// own, or the process ends.
//
// The caller starts this after answering the call, with a tunnel-lifetime
// context. Neither detaching nor canceling acts on the process itself, whose
// input stays open. After either, this still waits for a write to the process.
func (s *Session) ServeExec(
	ctx context.Context, taskID string, tunnel guestv1.ExecTunnel, task *Task,
) error {
	var offset uint64
	if tunnel.Offset != nil {
		offset = uint64(*tunnel.Offset) //nolint:gosec // The call decoder validates the offset.
	}

	reader, err := task.Log.Attach(offset)
	if err != nil {
		return fmt.Errorf("attach output: %w", err)
	}

	sent, input := make(chan struct{}), make(chan error, 1)

	go func() { input <- s.serveInput(ctx, taskID, tunnel.InputId, task, sent) }()

	err = s.serveOutput(ctx, taskID, tunnel.Id, reader, task.Process)

	reader.Close() // The log waits for a reader, and the input can go on for long.
	close(sent)

	inputErr := <-input
	if err == nil && !errors.Is(inputErr, shared.ErrMalformed) {
		return nil // The host has the exit status, which also ends the input.
	}

	return errors.Join(err, inputErr)
}

func (s *Session) serveOutput(
	ctx context.Context, taskID, tunnelID string, reader *tasklog.Reader, process Process,
) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	body, send := net.Pipe()
	defer func() { _, _ = send.Close(), body.Close() }()

	timer := time.AfterFunc(openTimeout, cancel)
	response, err := s.post(ctx, "/v1/execs/"+taskID, tunnelID, body)

	timer.Stop()

	if err != nil {
		return fmt.Errorf("open exec tunnel: %w", err)
	}

	defer func() { _ = response.Close() }()

	// A reader may pause for any time, so only the end of ctx unblocks a write.
	defer context.AfterFunc(ctx, func() { _, _ = body.Close(), response.Close() })()

	// Detect a reset even while waiting for output from a quiet command.
	ended := make(chan error, 1)

	go func() {
		_, err := io.Copy(io.Discard, response)
		ended <- err

		cancel()
	}()

	err = sendOutput(ctx, reader, send, process)
	if err != nil {
		return err
	}

	// Deliver EOF after the status and wait for the host to finish the stream.
	_ = send.Close()

	err = <-ended
	if err != nil {
		return fmt.Errorf("finish exec tunnel: %w", err)
	}

	return nil
}

func sendOutput(ctx context.Context, reader *tasklog.Reader, send net.Conn, process Process) error {
	if missed := reader.Missed(); missed != 0 {
		//nolint:gosec // The difference is within the validated log position range.
		count := int(missed)

		err := sendStatus(send, guestv1.ExecStatus{
			Type: guestv1.ExecStatusTypeTruncated, MissedBytes: &count, Code: nil, Lost: nil,
		})
		if err != nil {
			return err
		}
	}

	data := make([]byte, shared.MaxPayload)
	for {
		stream, count, err := reader.Read(ctx, data)
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return fmt.Errorf("read command output: %w", err)
		}

		err = sendFrame(send, shared.Frame{Channel: shared.Channel(stream), Payload: data[:count]})
		if err != nil {
			return err
		}
	}

	code, err := process.ExitCode(ctx)
	if err != nil {
		return fmt.Errorf("wait for exit code: %w", err)
	}

	status := guestv1.ExecStatus{
		Type:        guestv1.ExecStatusTypeExit,
		Code:        code,
		MissedBytes: nil,
		Lost:        nil,
	}
	if code == nil {
		lost := true
		status.Lost = &lost
	}

	return sendStatus(send, status)
}

func sendStatus(send net.Conn, status guestv1.ExecStatus) error {
	data, err := json.Marshal(status)
	if err != nil {
		return fmt.Errorf("encode exec status: %w", err)
	}

	return sendFrame(send, shared.Frame{Channel: shared.Status, Payload: data})
}

func sendFrame(send net.Conn, frame shared.Frame) error {
	return shared.WriteFrame(send, frame) //nolint:wrapcheck // reports a frame write failure
}
