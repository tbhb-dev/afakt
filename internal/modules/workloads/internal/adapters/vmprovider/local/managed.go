// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package local reaches the folders of the workloads from the server on this
// computer for the named worker that keeps them.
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
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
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

// Scan looks at each folder, and changes nothing. A list that may lack an instance
// says why.
func (s Server) Scan(ctx context.Context) workloads.Folders {
	provider, err := s.open(ctx)
	if err != nil {
		var none workloads.Folders

		none.Unread = []error{err}

		return none
	}

	return provider.Instances(ctx)
}

// Clean deletes what the supervisor of a dead instance has left, and releases the
// room of its disk.
func (s Server) Clean(ctx context.Context, instance workloads.Folder) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.Clean(ctx, instance.Dir)
}

// Answered records the server's last word about an instance in its folder.
func (s Server) Answered(ctx context.Context, instance workloads.Folder, answer string) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.Answered(instance, answer)
}

// Cause stores why the worker ends an instance, unless a reason is there already.
func (s Server) Cause(ctx context.Context, instance workloads.Folder, cause workloads.Cause) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.Cause(instance, cause)
}

// Adopt has the supervisor of an instance listen to the worker with this run.
func (s Server) Adopt(
	ctx context.Context, instance workloads.Folder, run int64,
) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.Adopt(ctx, instance, run)
}

// Stop ends the virtual machine of an instance, with the grace period of its stored
// reason, in the name of the worker with this run.
func (s Server) Stop(ctx context.Context, instance workloads.Folder, run int64) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	var grace time.Duration
	if instance.Cause != nil {
		grace = instance.Cause.Grace
	}

	return provider.Stop(ctx, instance, run, grace)
}

// OpenOutput opens a stream kept in the instance's folder.
func (s Server) OpenOutput(
	ctx context.Context, instance workloads.Folder, stream workloads.Stream,
) (io.ReadSeekCloser, error) {
	provider, err := s.open(ctx)
	if err != nil {
		return nil, err
	}

	return provider.OpenOutput(instance, stream)
}

// Patch reads what the supervisor has left of an instance's patch.
func (s Server) Patch(ctx context.Context, instance workloads.Folder) (workloads.KeptPatch, error) {
	provider, err := s.open(ctx)
	if err != nil {
		return workloads.KeptPatch{}, err
	}

	return provider.Patch(instance)
}

// Parts reads the sizes of the parts of a stream that the worker set out to send.
func (s Server) Parts(
	ctx context.Context, instance workloads.Folder, stream workloads.Stream,
) ([]int64, error) {
	provider, err := s.open(ctx)
	if err != nil {
		return nil, err
	}

	return provider.Parts(instance, stream)
}

// KeepParts stores those sizes in the instance's folder.
func (s Server) KeepParts(
	ctx context.Context, instance workloads.Folder, stream workloads.Stream, sizes []int64,
) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.KeepParts(instance, stream, sizes)
}

// Prepare gets the images of an instance, without booting. It refuses an instance whose
// disks the computer has too little space for.
func (s Server) Prepare(
	ctx context.Context, needs workloads.Preparation, image workloads.InstanceImage,
	progress func(int64),
) error {
	provider, err := s.readied(ctx)
	if err != nil {
		return err
	}

	err = errors.Join(s.space(provider.State), provider.CheckScope(ctx))
	if err == nil {
		err = provider.Prepare(ctx, needs, image, progress)
	}

	if err != nil && ctx.Err() == nil {
		err = workloads.PreparationError{Reason: s.reason(provider.State, err), Cause: err}
	}

	return err
}

// Intend stores the intent to claim an instance.
func (s Server) Intend(ctx context.Context, intent workloads.Intent) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.Intend(intent)
}

// Received stores the answer to the claim of an instance.
func (s Server) Received(
	ctx context.Context, instance workloads.Folder, answer workloads.ClaimAnswer,
) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.Received(instance, answer)
}

// Boot boots a claimed instance, if it's still due and the worker has the room.
func (s Server) Boot(
	ctx context.Context, instance workloads.Folder, run int64, room func(context.Context) bool,
	reissue func(context.Context) (handover.Access, error),
) error {
	provider, err := s.readied(ctx)
	if err != nil {
		return err
	}

	return provider.RunInstance(ctx, instance, run, room, reissue)
}

// Input puts the input of an instance into its folder.
func (s Server) Input(ctx context.Context, instance workloads.Folder, data []byte) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.Input(instance, data)
}

// DropInput deletes the input of an instance whose virtual machine is gone.
func (s Server) DropInput(ctx context.Context, instance workloads.Folder) error {
	provider, err := s.open(ctx)
	if err != nil {
		return err
	}

	return provider.DropInput(instance)
}

// readied is open for an instance that's to boot: with the supervisor beside this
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

// space refuses an instance when the disk of folder has too little room left.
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
