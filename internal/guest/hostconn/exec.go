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

// Task is a process with its output. Attach the reader before the process
// starts, so that no output can pass it.
type Task struct {
	Process Process
	Output  *tasklog.Reader
}

// ServeExec opens the only two streams of a task, and returns once both have
// ended.
//
// It sends the output until its log ends, and then the exit code. If the log
// failed, the host still gets what was left in it, and then the end of the stream
// without an exit code, so that it knows that output is lost. The position in the
// tunnel has no effect. Input goes to the process until the
// host ends the stream or the process ends.
//
// The caller starts this after answering the call, with a tunnel-lifetime
// context. Neither detaching nor canceling acts on the process itself, whose
// input stays open. After either, this still waits for a write to the process.
// It closes the reader in any case.
func (s *Session) ServeExec(
	ctx context.Context, taskID string, tunnel guestv1.ExecTunnel, task *Task,
) error {
	sent, input := make(chan struct{}), make(chan error, 1)

	go func() { input <- s.serveInput(ctx, taskID, tunnel.InputId, task.Process, sent) }()

	err := s.serveOutput(ctx, taskID, tunnel.Id, task.Output, task.Process)

	task.Output.Close() // The log waits for a reader, and the input can go on for long.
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
	err := s.upload(ctx, "/v1/execs/"+taskID, tunnelID,
		func(ctx context.Context, send net.Conn) error {
			defer reader.Close() // The log waits for a reader, and the host can take long.

			return sendOutput(ctx, reader, send, process)
		})
	if err != nil {
		return fmt.Errorf("exec tunnel: %w", err)
	}

	return nil
}

// upload opens a tunnel for bytes to the host, and has send write to it. It
// returns once the host has ended the tunnel too, or with the error of send,
// whose context also ends when the host resets the tunnel. After an error, the
// host sees the tunnel end all the same, so what send writes last has to say that
// it's whole.
func (s *Session) upload(
	ctx context.Context, path, tunnelID string, send func(context.Context, net.Conn) error,
) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	body, conn := net.Pipe()
	defer func() { _, _ = conn.Close(), body.Close() }()

	timer := time.AfterFunc(openTimeout, cancel)
	response, err := s.post(ctx, path, tunnelID, body)

	timer.Stop()

	if err != nil {
		return fmt.Errorf("open: %w", err)
	}

	defer func() { _ = response.Close() }()

	// A reader may pause for any time, so only the end of ctx unblocks a write.
	defer context.AfterFunc(ctx, func() { _, _ = body.Close(), response.Close() })()

	// Detect a reset even while send has nothing to write.
	ended := make(chan error, 1)

	go func() {
		_, err := io.Copy(io.Discard, response)
		ended <- err

		cancel()
	}()

	failure := send(ctx, conn)

	// net/http can still have output to send. So deliver EOF after it, also after a
	// failure, and wait for the host to finish the stream. The end of ctx ends that.
	_ = conn.Close()

	err = <-ended

	switch {
	case failure != nil:
		return failure
	case err != nil:
		return fmt.Errorf("finish: %w", err)
	default:
		return nil
	}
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
		if err == io.EOF { //nolint:errorlint // A wrapped one isn't the end of the log.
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
	return shared.WriteFrame(send, frame)
}
