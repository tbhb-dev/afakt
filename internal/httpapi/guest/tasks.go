// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guest

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/guestclient"
)

const (
	// resizeTimeout is how long a process may take to apply a window size.
	resizeTimeout = 2 * time.Second
	// maxInteger is the largest number that the host takes.
	maxInteger = 1<<53 - 1
)

// EndTaskInput ends a task's input.
func (h *Handler) EndTaskInput(
	writer http.ResponseWriter,
	request *http.Request,
	callID guestclient.TaskId,
) {
	task, err := h.guest.Task(request.Context(), callID, noOutput)
	if err == nil {
		err = task.Process.CloseWrite()
	}

	_ = answer(writer, nil, err) // The host has the failure in its answer.
}

// ResizeTask sets the size of a task's terminal. A size that fails isn't worth a failure of the host's session.
func (h *Handler) ResizeTask(
	writer http.ResponseWriter,
	request *http.Request,
	callID guestclient.TaskId,
) {
	var params guestclient.TtySize
	if !accept(writer, request, &params, checkSize) {
		return
	}

	task, err := h.guest.Task(request.Context(), callID, noOutput)
	if err != nil {
		fail(writer, err)

		return
	}

	ctx, cancel := context.WithTimeout(request.Context(), resizeTimeout)
	defer cancel()

	if applied := size(&params); applied != nil {
		_ = task.Process.Resize(ctx, uint32(applied.Width), uint32(applied.Height))
	}

	writer.WriteHeader(http.StatusNoContent)
}

// TaskExit waits for a task to end.
func (h *Handler) TaskExit(
	writer http.ResponseWriter,
	request *http.Request,
	callID guestclient.TaskId,
) {
	task, err := h.guest.Task(request.Context(), callID, noOutput)
	if err != nil {
		fail(writer, err)

		return
	}

	wait(writer, request, func(ctx context.Context) (any, error) {
		code, err := task.Process.ExitCode(ctx)
		if err != nil {
			return nil, fmt.Errorf("wait for the task: %w", err)
		}

		result := guestclient.TaskExit{Code: code, Lost: nil}
		if code == nil {
			lost := true
			result.Lost = &lost
		}

		return result, nil
	})
}

// ContainerExit waits for a container's first process to end.
func (h *Handler) ContainerExit(
	writer http.ResponseWriter,
	request *http.Request,
	name guestclient.ContainerName,
) {
	waiter, err := h.guest.ContainerExit(request.Context(), name)
	if err != nil {
		fail(writer, err)

		return
	}

	wait(writer, request, func(ctx context.Context) (any, error) {
		exit, err := waiter(ctx)
		if err != nil {
			return nil, fmt.Errorf("wait for the container: %w", err)
		}

		result := guestclient.ContainerExit{
			Reason: guestclient.ExitReason(exit.Reason), Code: exit.Code,
			FinishedAtMs: int(max(exit.Finished.UnixMilli(), 0)), StartedAtMs: nil,
		}

		if !exit.Started.IsZero() {
			started := int(exit.Started.UnixMilli())
			result.StartedAtMs = &started
		}

		return result, nil
	})
}

// wait sends the headers, and the body once task returns.
func wait(writer http.ResponseWriter, request *http.Request, task work) {
	if begin(writer, "application/json") != nil {
		return
	}

	result, err := task(request.Context())
	if err != nil {
		panic(http.ErrAbortHandler) // The host learns that there's no answer.
	}

	_ = answer(writer, result, nil) // The host is gone, and there's nobody to tell.
}
