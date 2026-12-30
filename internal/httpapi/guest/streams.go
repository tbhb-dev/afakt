// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guest

import (
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	// maxPiece is the most bytes of output in one event, which the host takes.
	maxPiece = 32 << 10
	// exitLinger is how long a command's exit status may take to reach the host before its input's call ends, so
	// that the host knows why it did.
	exitLinger = 250 * time.Millisecond
	// noOutput asks for a task without its output.
	noOutput = -1
)

// stream is the answer of a call that goroutines other than its handler's touch. Once end has returned, none of
// them reaches the writer, which net/http doesn't allow after the handler.
type stream struct {
	writing sync.Mutex // held while the answer gets something
	mu      sync.Mutex // guards over, and is never held while a write waits
	over    bool
	writer  http.ResponseWriter
}

func (s *stream) end() {
	s.mu.Lock()
	s.over = true
	s.mu.Unlock()

	s.writing.Lock() // Waits for a write that runs.
	defer s.writing.Unlock()
}

// interrupt ends what waits, with the writer's deadline for reads of the request's body or for writes of the
// answer. A passed deadline for writes resets the call, so it's only for an answer that has started.
func (s *stream) interrupt(deadline func(*http.ResponseController, time.Time) error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.over {
		_ = deadline(http.NewResponseController(s.writer), time.Now())
	}
}

func (s *stream) interruptRead() { s.interrupt((*http.ResponseController).SetReadDeadline) }

// begin sends the status and the headers of a stream at once.
func begin(writer http.ResponseWriter, kind string) error {
	writer.Header().Set("Content-Type", kind)
	writer.WriteHeader(http.StatusOK)

	err := http.NewResponseController(writer).Flush()
	if err != nil {
		return fmt.Errorf("start the stream: %w", err)
	}

	return nil
}

// TaskOutput sends a task's output until its log ends, and then the exit code. If the log fails, the host still gets
// what was left in it, and then the end of the stream without an exit event, so that it knows that output is lost.
// Ending the call detaches, and does nothing to the task.
func (h *Handler) TaskOutput(
	writer http.ResponseWriter,
	request *http.Request,
	callID guestclient.TaskId,
	params guestclient.TaskOutputParams,
) {
	var offset int64
	if params.Offset != nil {
		offset = *params.Offset
	}

	if offset < 0 {
		fail(writer, invalid(errRange))

		return
	}

	task, err := h.guest.Task(request.Context(), callID, offset)
	if err != nil {
		fail(writer, err)

		return
	}

	defer task.Output.Close() // The log waits for a reader.

	if begin(writer, "application/x-ndjson") != nil {
		return
	}

	// A failure ends the stream without an exit event, which says all that the host needs.
	err = sendOutput(request.Context(), writer, task.Output)
	if err != nil {
		return
	}

	task.Output.Close()

	sendExit(request.Context(), writer, task.Process)
}

func sendExit(ctx context.Context, writer http.ResponseWriter, process workloads.GuestProcess) {
	code, err := process.ExitCode(ctx)
	if err != nil {
		return
	}

	event := event(guestclient.TaskEventTypeExit)
	event.Code = code

	if code == nil {
		lost := true
		event.Lost = &lost
	}

	_ = send(writer, event) // The host is gone, and there's nobody to tell.
}

// event is an event of this type, to which its members get added.
func event(kind guestclient.TaskEventType) guestclient.TaskEvent {
	return guestclient.TaskEvent{Type: kind, Code: nil, Data: nil, Lost: nil, MissedBytes: nil}
}

// sendOutput sends the output until its log ends.
func sendOutput(
	ctx context.Context,
	writer http.ResponseWriter,
	output workloads.GuestOutput,
) error {
	if missed := output.Missed(); missed > 0 {
		truncated := event(guestclient.TaskEventTypeTruncated)
		count := int(min(missed, maxInteger))
		truncated.MissedBytes = &count

		err := send(writer, truncated)
		if err != nil {
			return err
		}
	}

	data := make([]byte, maxPiece)

	for {
		from, count, err := output.Read(ctx, data)
		// A wrapped io.EOF isn't the end of the log.
		if errors.Is(err, io.EOF) && errors.Unwrap(err) == nil {
			return nil
		}

		if err != nil {
			return fmt.Errorf("read the task's output: %w", err)
		}

		piece := event(guestclient.TaskEventTypeStdout)
		if from == workloads.GuestStderr {
			piece = event(guestclient.TaskEventTypeStderr)
		}

		encoded := base64.StdEncoding.EncodeToString(data[:count])
		piece.Data = &encoded

		err = send(writer, piece)
		if err != nil {
			return err
		}
	}
}

// send writes one event on its line, and sends it on its way.
func send(writer http.ResponseWriter, event guestclient.TaskEvent) error {
	line, err := json.Marshal(event)
	if err == nil {
		_, err = writer.Write(append(line, '\n'))
	}

	if err == nil {
		err = http.NewResponseController(writer).Flush()
	}

	if err != nil {
		return fmt.Errorf("send an event: %w", err)
	}

	return nil
}

// TaskInput writes the body to the task until the body or the task ends. The end of the body leaves the input open,
// and so does a call that's cut off, after the bytes that had arrived.
func (h *Handler) TaskInput(
	writer http.ResponseWriter,
	request *http.Request,
	callID guestclient.TaskId,
) {
	ctx, cancel := context.WithCancel(request.Context())
	defer cancel()

	task, err := h.guest.Task(ctx, callID, noOutput)
	if err != nil {
		fail(writer, err)

		return
	}

	if watcher, ok := task.Process.(workloads.GuestInputWatcher); ok {
		defer watcher.InputEnded()
	}

	if begin(writer, "application/octet-stream") != nil {
		return
	}

	reply := new(stream)
	reply.writer = writer

	defer reply.end()

	exited := watchExit(ctx, task.Process, reply)

	err = copyInput(task.Process, request.Body)
	if err == nil {
		return
	}

	select {
	case <-exited:
	case <-ctx.Done():
	case <-time.After(exitLinger): // A write also fails when the command has just ended.
		panic(http.ErrAbortHandler) // The host learns that not all of its input arrived.
	}
}

// watchExit ends the read of the input a moment after the process has ended, because a host that waits to send more
// input must not outwait the command. It returns what closes once the process has ended.
func watchExit(ctx context.Context, process workloads.GuestProcess, reply *stream) <-chan struct{} {
	exited := make(chan struct{})

	go func() {
		_, err := process.ExitCode(ctx)
		if err != nil {
			return
		}

		close(exited)

		select {
		case <-ctx.Done():
		case <-time.After(exitLinger):
			reply.interruptRead()
		}
	}()

	return exited
}

// copyInput passes what arrives on to the process, until the body ends.
func copyInput(process workloads.GuestProcess, body io.Reader) error {
	data := make([]byte, maxPiece)

	for {
		count, err := body.Read(data)
		if count > 0 {
			_, failed := process.Write(data[:count])
			if failed != nil {
				return fmt.Errorf("write the input: %w", failed)
			}
		}

		if errors.Is(err, io.EOF) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("read the input: %w", err)
		}
	}
}
