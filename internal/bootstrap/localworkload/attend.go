// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package localworkload

import (
	"context"
	"errors"
	"io"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	unknownStatus = -1 // The exit status of a main process that nobody knows.
	removeLimit   = 30 * time.Second
)

// attachedWorkload is a new workload whose main process the caller waits for, as
// a vmprovider.Attached is.
type attachedWorkload interface {
	Follow(ctx context.Context, size *workload.TerminalSize, stdout, stderr io.Writer) error
	Wait() (workload.Exit, error)
	Remove(ctx context.Context) error
	Close() error // Closes the pipe that the supervisor watches.
}

// attendHeadless starts the main process, waits until it or ctx ends, and removes the
// workload. With a known exit status, an error is from the removal.
func attendHeadless(
	ctx context.Context, attached attachedWorkload, stdout, stderr io.Writer,
) (int, error) {
	code := unknownStatus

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
	return code, errors.Join(err, attached.Remove(removal), attached.Close())
}
