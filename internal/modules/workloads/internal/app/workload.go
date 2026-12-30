// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"io"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Host has the local workloads of this computer.
type Host interface {
	Local
	// Open returns what boots a new workload, and the path of the server's socket for
	// model requests.
	Open(ctx context.Context) (Boot, string, error)
	View(ctx context.Context, workloadID string) (workloads.LocalView, error)
	List(ctx context.Context) ([]workloads.Local, error)
	// Delete stops a workload whose supervisor runs, or discards one without.
	Delete(ctx context.Context, workloadID string) error
}

// ModelSocket knows the socket where the server takes model requests.
type ModelSocket interface {
	// Check returns an error if no server answers at path, or if other users could.
	Check(ctx context.Context, path string) error
}

// DiskSpace knows how much room the disks of this computer have.
type DiskSpace interface {
	// Free returns the free bytes of the disk that holds folder.
	Free(folder string) (uint64, error)
}

// Signals catches the signals that ask a command to end.
type Signals interface {
	// Interrupts gets each Ctrl-C and SIGTERM until its caller calls what it returns.
	Interrupts() (<-chan workloads.Signal, func())
	// Hangup returns ctx, also canceled by a closed terminal. The last result is false
	// if that can't cancel it.
	Hangup(ctx context.Context) (context.Context, context.CancelFunc, bool)
}

// Service does what the commands for local workloads ask for.
type Service struct {
	Host        Host
	ModelSocket ModelSocket
	DiskSpace   DiskSpace
	Signals     Signals
	Terminal    Terminal
	Repository  Repository
	Faults      Faults
	// Unavailable says why this system has no local workloads. Nil means that it does.
	Unavailable error
}

// NewService returns the commands for local workloads with what d has for them.
// unavailable says why this system has no local workloads, and is nil if it does.
func NewService(d Deps, unavailable error) Service {
	return Service{
		Host: d.Host, ModelSocket: d.ModelSocket, DiskSpace: d.DiskSpace, Signals: d.Signals,
		Terminal: d.Terminal, Repository: d.Repository, Faults: d.Faults, Unavailable: unavailable,
	}
}

// List describes the local workloads, newest first.
func (s Service) List(ctx context.Context) ([]workloads.Local, error) {
	if s.Unavailable != nil {
		return nil, s.Unavailable
	}

	found, err := s.Host.List(ctx)

	return found, errors.Join(err)
}

// View describes one local workload.
func (s Service) View(ctx context.Context, workloadID string) (workloads.LocalView, error) {
	var view workloads.LocalView

	if s.Unavailable != nil {
		return view, s.Unavailable
	}

	view, err := s.Host.View(ctx, workloadID)

	return view, errors.Join(err)
}

// Delete stops a local workload whose supervisor runs, or discards one without.
// Either way, its folder and disks are removed.
func (s Service) Delete(ctx context.Context, workloadID string) error {
	if s.Unavailable != nil {
		return s.Unavailable
	}

	return errors.Join(s.Host.Delete(ctx, workloadID))
}

// Exec runs args in a live local workload. A nil stdin gives it an empty input.
func (s Service) Exec(ctx context.Context, workloadID string, args []string,
	stdin io.Reader, stdout, stderr io.Writer,
) (int, error) {
	if s.Unavailable != nil {
		return 0, s.Unavailable
	}

	interrupts, ignore := s.Signals.Interrupts()
	defer ignore()

	return Exec(ctx, s.Host, s.Faults, workloadID, args, stdin, stdout, stderr, interrupts)
}

// Shell opens a terminal in a live local workload.
func (s Service) Shell(ctx context.Context, workloadID, terminalType string,
	stdin io.Reader, stdout, stderr io.Writer,
) (int, error) {
	if s.Unavailable != nil {
		return 0, s.Unavailable
	}

	interrupts, ignore := s.Signals.Interrupts()
	defer ignore()

	return Shell(ctx, s.Host, s.Faults, s.Terminal, workloadID, terminalType,
		stdin, stdout, stderr, interrupts)
}
