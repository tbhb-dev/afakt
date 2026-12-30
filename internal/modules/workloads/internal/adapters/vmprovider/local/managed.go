// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package local

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders"
	"go.tbhb.dev/afakt/internal/platform/program"
)

var (
	errNoManagedFolder = errors.New("no folder for the workloads from the server")
	errNoSpace         = errors.New("the disk for workloads has too little space left")
)

// Server reaches the folders of the workloads from the server on this computer,
// for the named worker that keeps them.
type Server struct {
	// Folders resolves the folders for these workloads. Each call of a method asks once.
	Folders func(context.Context) (folders.Folders, error)
	// Free returns the free space of the disk with a folder. Nil doesn't look.
	//exhaustruct:optional
	Free func(folder string) (uint64, error)
	// VMImage is the path of a local VM image archive to boot in place of the
	// pinned registry image. Empty fetches the pinned image.
	//exhaustruct:optional
	VMImage string
}

// Scan looks at each folder, and changes nothing. A list that may lack a start
// says why.
func (s Server) Scan(ctx context.Context) workloads.Folders {
	provider, err := s.open(ctx)
	if err != nil {
		var none workloads.Folders

		none.Unread = []error{err}

		return none
	}

	return provider.Starts(ctx)
}

// Clean deletes what the supervisor of a dead start has left.
func (s Server) Clean(ctx context.Context, start workloads.Folder) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.Clean(start.Dir)
}

// Answered records the server's last word about a start in its folder.
func (s Server) Answered(ctx context.Context, start workloads.Folder, answer string) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.Answered(start, answer)
}

// Cause stores why the worker ends a start, unless a reason is there already.
func (s Server) Cause(ctx context.Context, start workloads.Folder, cause workloads.Cause) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.Cause(start, cause)
}

// Stop ends the virtual machine of a start, with the grace period of its stored
// reason.
func (s Server) Stop(ctx context.Context, start workloads.Folder) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	var grace time.Duration
	if start.Cause != nil {
		grace = start.Cause.Grace
	}

	return provider.Stop(ctx, start, grace)
}

// OpenOutput opens a stream kept in the start's folder.
func (s Server) OpenOutput(
	ctx context.Context, start workloads.Folder, stream workloads.Stream,
) (io.ReadSeekCloser, error) {
	provider, err := s.open(ctx)
	if err != nil {
		return nil, err
	}

	return provider.OpenOutput(start, stream)
}

// Parts reads the sizes of the parts of a stream that the worker set out to send.
func (s Server) Parts(
	ctx context.Context, start workloads.Folder, stream workloads.Stream,
) ([]int64, error) {
	provider, err := s.open(ctx)
	if err != nil {
		return nil, err
	}

	return provider.Parts(start, stream)
}

// KeepParts stores those sizes in the start's folder.
func (s Server) KeepParts(
	ctx context.Context, start workloads.Folder, stream workloads.Stream, sizes []int64,
) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.KeepParts(start, stream, sizes)
}

// Prepare gets the images of a start, without booting. It refuses a start whose
// disks the computer has too little space for.
func (s Server) Prepare(
	ctx context.Context, needs workloads.Preparation, progress func(int64),
) error {
	provider, err := s.readied(ctx)
	if err != nil {
		return err
	}

	err = s.space(provider.State)
	if err == nil {
		err = provider.Prepare(ctx, needs, progress)
	}

	if err != nil && ctx.Err() == nil {
		err = workloads.PreparationError{Reason: s.reason(provider.State, err), Cause: err}
	}

	return err
}

// Intend stores the intent to claim a start.
func (s Server) Intend(ctx context.Context, intent workloads.Intent) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.Intend(intent)
}

// Received stores the answer to the claim of a start.
func (s Server) Received(
	ctx context.Context, start workloads.Folder, answer workloads.ClaimAnswer,
) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.Received(start, answer)
}

// Boot boots a claimed start, if it's still due and the worker has the room.
func (s Server) Boot(
	ctx context.Context, start workloads.Folder, room func(context.Context) bool,
) error {
	provider, err := s.readied(ctx)
	if err != nil {
		return err
	}

	return provider.RunStart(ctx, start, room)
}

// Input puts the input of a start into its folder.
func (s Server) Input(ctx context.Context, start workloads.Folder, data []byte) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.Input(start, data)
}

// DropInput deletes the input of a start whose virtual machine is gone.
func (s Server) DropInput(ctx context.Context, start workloads.Folder) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.DropInput(start)
}

// Held returns the starts whose virtual machine isn't proven gone. They take
// room like a launch does.
func (s Server) Held(ctx context.Context) (workloads.Locks, error) {
	found := s.Scan(ctx)

	var locks workloads.Locks

	for _, start := range found.Starts {
		if takesRoom(start) {
			locks.Held = append(locks.Held, start.WorkloadID)
		}
	}

	locks.Unread = errors.Join(found.Unread...)

	return locks, nil
}

// takesRoom says whether the start counts against the worker's room: from the
// intent to claim it until its virtual machine is proven gone.
func takesRoom(start workloads.Folder) bool {
	waits := start.Unclaimed || start.Unbooted && start.Cause == nil

	return start.Answer == "" && (!start.Gone || waits)
}

// readied is open for a start that's to boot: with the supervisor beside this
// program, the folders, and the blank disks.
func (s Server) readied(ctx context.Context) (vmprovider.Provider, error) {
	provider, err := s.open(ctx)
	if err != nil {
		return provider, err
	}

	binary, err := SupervisorBinary()
	if err != nil {
		return provider, errors.Join(err)
	}

	provider.Binary = binary

	err = storage(provider)

	return provider, errors.Join(err)
}

// SupervisorBinary finds the supervisor beside the worker.
func SupervisorBinary() (string, error) {
	binary, err := program.Find("afakt-workload-next")

	return binary, errors.Join(err)
}

// storage checks the control path, makes the folders private, and prepares the disks.
func storage(provider vmprovider.Provider) error {
	err := provider.CheckControlPath()
	if err != nil {
		return errors.Join(err)
	}

	for _, folder := range []string{provider.Assets, provider.State, provider.Cache, provider.Logs} {
		// An assets folder of the operator's own has no log folder beside it.
		if folder == "" {
			continue
		}

		// A folder that was already there may be open to others.
		err = files.MakePrivate(folder)
		if err != nil {
			return errors.Join(err)
		}
	}

	return errors.Join(vmprovider.PrepareDisks(filepath.Clean(provider.Assets)))
}

// space refuses a start when the disk of folder has too little room left.
func (s Server) space(folder string) error {
	if s.Free == nil {
		return nil
	}

	free, err := s.Free(folder)
	if err == nil && free < domain.MinFreeSpace {
		err = errNoSpace
	}

	return errors.Join(err)
}

// reason says why a preparation in folder failed.
func (s Server) reason(folder string, failure error) string {
	if s.Free != nil {
		free, err := s.Free(folder)
		if err == nil && free < domain.MinFreeSpace {
			return domain.DiskFull
		}
	}

	return vmprovider.PreparationReason(failure)
}

func (s Server) open(ctx context.Context) (vmprovider.Provider, error) {
	paths, err := s.Folders(ctx)
	if err == nil && paths.State == "" {
		err = errNoManagedFolder
	}

	if err != nil {
		var none vmprovider.Provider

		return none, errors.Join(err)
	}

	provider := managed(paths)
	provider.VMImage = s.VMImage

	return provider, nil
}

// managed is the provider of the workloads from the server in paths, their folders.
func managed(paths folders.Folders) vmprovider.Provider {
	var provider vmprovider.Provider

	provider.Assets, provider.State, provider.Logs = paths.Assets, paths.State, paths.Logs
	provider.Cache, provider.Sockets, provider.Link = paths.Cache, paths.Runtime, paths.Link
	provider.Managed = true

	return provider
}
