// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	// UnknownStatus is the exit status of a main process that nobody knows.
	UnknownStatus = -1

	removeLimit = 30 * time.Second
)

// Attached is a new workload whose main process the caller waits for.
type Attached interface {
	Process

	// Follow starts the main process, and copies its output until Wait returns.
	Follow(ctx context.Context, size *workload.TerminalSize, stdout, stderr io.Writer) error
	// Remove deletes the workload, or returns ErrFilesLeft.
	Remove(ctx context.Context) error
	Close() error // Closes the pipe that the supervisor watches.
}

// AttendHeadless starts the main process, waits until it or ctx ends, and removes the
// workload. With a known exit status, an error is from the removal. An error of the
// removal has [workload.ErrNotRemoved].
func AttendHeadless(
	ctx context.Context, attached Attached, stdout, stderr io.Writer,
) (int, error) {
	code := UnknownStatus

	// The end of ctx gives up the output, which ends the wait.
	err := attached.Follow(ctx, nil, stdout, stderr)
	if err == nil {
		var exit workload.Exit

		exit, err = attached.Wait()
		if err == nil {
			code = exit.Code
		}
	}

	removal, cancel := context.WithTimeout(context.WithoutCancel(ctx), removeLimit)
	defer cancel()

	// The pipe closes last: a supervisor that's left then removes itself.
	left := errors.Join(attached.Remove(removal), attached.Close())
	if left != nil {
		left = fmt.Errorf("%w: %w", workload.ErrNotRemoved, left)
	}

	return code, errors.Join(err, left)
}
