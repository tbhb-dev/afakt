// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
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

// AttendHeadless starts the main process, gives it all of stdin, waits until it or ctx
// ends, and removes the workload. If stdin can't be read to its end, the process gets a
// KILL and has no known status. With a known exit status, an error is from the removal.
func AttendHeadless(
	ctx context.Context, attached Attached, stdin io.Reader, stdout, stderr io.Writer,
) (int, error) {
	code := UnknownStatus

	// The end of ctx gives up the output, which ends the wait.
	err := attached.Follow(ctx, nil, stdout, stderr)
	if err == nil {
		var status int

		status, err = follow(attached, passInput(stdin, attached.Stdin()), nil)
		if err == nil {
			code = status
		}
	}

	removal, cancel := context.WithTimeout(context.WithoutCancel(ctx), removeLimit)
	defer cancel()

	// The pipe closes last: a supervisor that's left then removes itself.
	return code, errors.Join(err, attached.Remove(removal), attached.Close())
}
