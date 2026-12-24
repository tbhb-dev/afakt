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

// Process gives the recorded exit code of a command, even after it exits.
// A code is 0 to 255. A nil code means its exit code is lost. The wait respects ctx.
type Process interface {
	ExitCode(ctx context.Context) (*int, error)
}

// ServeExec opens the output stream at the requested position and follows
// the log until it closes. The producer closes the log after its last write.
// The caller starts this after answering the call, with a tunnel-lifetime
// context. Neither detaching nor canceling acts on the process itself.
func (s *Session) ServeExec(
	ctx context.Context,
	taskID string,
	tunnel guestv1.ExecTunnel,
	log *tasklog.Log,
	process Process,
) error {
	var offset uint64
	if tunnel.Offset != nil {
		offset = uint64(*tunnel.Offset) //nolint:gosec // The call decoder validates the offset.
	}

	reader, err := log.Attach(offset)
	if err != nil {
		return fmt.Errorf("attach output: %w", err)
	}

	defer reader.Close()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	body, send := net.Pipe()
	defer func() { _, _ = send.Close(), body.Close() }()

	timer := time.AfterFunc(openTimeout, cancel)
	response, err := s.post(ctx, "/v1/execs/"+taskID, tunnel.Id, body)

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
