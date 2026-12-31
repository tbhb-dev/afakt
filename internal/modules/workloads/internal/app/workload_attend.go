// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"io"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// UnknownStatus is the exit status of a main process that nobody knows.
const UnknownStatus = -1

// Attached is a new workload whose main process the caller waits for.
type Attached interface {
	Process

	// Follow starts the main process, and copies its output until Wait returns.
	Follow(ctx context.Context, size *workloads.TerminalSize, stdout, stderr io.Writer) error
	// Remove deletes the workload, or returns ErrFilesLeft.
	Remove(ctx context.Context) error
	Close() error // Closes the pipe that the supervisor watches.
}
