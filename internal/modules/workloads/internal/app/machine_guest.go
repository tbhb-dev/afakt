// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"io"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Guest owns the resources of one launch until Shutdown or Kill returns.
type Guest interface {
	Health(ctx context.Context) error
	Exec(
		ctx context.Context,
		command workloads.Command,
		stdin io.Reader,
		stdout, stderr io.Writer,
	) (workloads.Exit, error)
	Start(ctx context.Context, command workloads.Command, stdout, stderr io.Writer) (Process, error)
	// Shutdown saves the guest's files and keeps them.
	Shutdown(ctx context.Context) error
	// Kill deletes the guest's files, or returns ErrFilesLeft.
	Kill(ctx context.Context) error
}

// Process streams output to Instance's stdout and stderr writers until Wait returns.
// A nonzero exit status is a result, not a transport error.
type Process interface {
	Stdin() io.WriteCloser
	Signal(signal workloads.Signal) error
	// Resize changes the size of the command's terminal. No side of it may be zero.
	// Without a terminal, it returns ErrUnsupported. It can wait for a command that
	// reads slowly, but only until the command or Instance's context ends.
	Resize(size workloads.TerminalSize) error
	Wait() (workloads.Exit, error)
}
