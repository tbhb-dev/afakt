// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

import (
	"context"
	"io"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// VMProvider launches independently managed guests.
type VMProvider interface {
	Launch(ctx context.Context, spec workload.WorkloadSpec) (Guest, error)
	// Discard destroys any guest of the spec's workload under spec.Owner, and
	// boots none. It returns nil only once no such guest is running.
	Discard(ctx context.Context, spec workload.WorkloadSpec) error
}

// Guest owns the resources of one launch until Shutdown or Kill returns.
type Guest interface {
	Health(ctx context.Context) error
	Exec(
		ctx context.Context,
		command workload.Command,
		stdin io.Reader,
		stdout, stderr io.Writer,
	) (workload.Exit, error)
	Start(ctx context.Context, command workload.Command, stdout, stderr io.Writer) (Process, error)
	// Shutdown saves the guest's files and keeps them.
	Shutdown(ctx context.Context) error
	// Kill deletes the guest's files, or returns ErrFilesLeft.
	Kill(ctx context.Context) error
}

// Process streams output to Start's stdout and stderr writers until Wait returns.
// A nonzero exit status is a result, not a transport error.
type Process interface {
	Stdin() io.WriteCloser
	Signal(signal workload.Signal) error
	// Resize changes the size of the command's terminal. No side of it may be zero.
	// Without a terminal, it returns ErrUnsupported. It can wait for a command that
	// reads slowly, but only until the command or Start's context ends.
	Resize(size workload.TerminalSize) error
	Wait() (workload.Exit, error)
}

// LeaseStore records each lease state and its triggering event together.
// The initial request has an empty action. Reject stale generations.
type LeaseStore interface {
	RecordLease(ctx context.Context, lease workload.Lease, action workload.Action) error
}
