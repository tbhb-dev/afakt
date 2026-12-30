// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package local finds the workloads on this computer, lets commands into them, and
// removes them.
package local

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/folders"
	"go.tbhb.dev/afakt/internal/driver/programs/host"
	"go.tbhb.dev/afakt/internal/support/faults"
)

var errBooting = errors.New("still booting: wait for it to start, then run the command again")

// Unavailable returns the driver's reason why this system can't run local workloads.
func Unavailable() error { return errors.Join(host.Driver{}.CheckWorkloads()) }

// Host reaches the workloads on this computer.
type Host struct {
	// Folders resolves the folders for local workloads. Each call of a method asks once.
	Folders func(context.Context) (folders.Folders, error)
	// Managed resolves the folders for the workloads from the server.
	Managed func(context.Context) (folders.Folders, error)
	// Progress returns where a person sees the progress of a start, or nil if nobody does.
	Progress func() io.Writer
	// Telemetry records the calls of image fetches. Nil records nothing.
	Telemetry *faults.Telemetry //exhaustruct:optional
	// PullImage has the server download afakt's private image, for a command. A named worker
	// has none, and takes the image from its cache.
	PullImage func(ctx context.Context, reference string) (digest string, err error) //exhaustruct:optional
}

// Open returns what boots a new workload, and the path of the server's socket for
// model requests.
//
//nolint:ireturn // Its caller wants the interface.
func (h Host) Open(ctx context.Context) (app.Boot, string, error) {
	provider, err := h.open(ctx)
	if err != nil {
		return nil, "", err
	}

	provider.Progress, provider.Telemetry = h.Progress(), h.Telemetry
	provider.PullImage = h.PullImage

	return &boot{provider: provider}, provider.Link, nil
}

// Held tries the lock of each slot of a named worker on this computer once.
func (h Host) Held(ctx context.Context) (workload.Locks, error) {
	provider, err := h.open(ctx)
	if err != nil {
		var none workload.Locks

		return none, err
	}

	held, unread := provider.HeldSlots()

	return workload.Locks{Held: held, Unread: unread}, nil
}

// Enter finds a live workload whose main process hasn't ended. It gives a silent
// one until wait to answer.
//
//nolint:ireturn // The provider returns the Guest port.
func (h Host) Enter(
	ctx context.Context, workloadID string, wait time.Duration,
) (app.Guest, error) {
	provider, err := h.openFor(ctx, workloadID)
	if err != nil {
		return nil, err
	}

	// The virtual machine stops after that, so don't ask it.
	err = checkExit(provider, workloadID)
	if err != nil {
		return nil, err
	}

	guest, err := find(provider, workloadID) //nolint:contextcheck // Its watch outlives the caller.
	if err == nil {
		err = await(ctx, provider, guest, workloadID, wait)
	}

	// The main process can end meanwhile, and is then the reason why it failed.
	ended := checkExit(provider, workloadID)
	if ended != nil {
		return nil, ended
	}

	if err != nil {
		return nil, err
	}

	return guest, nil
}

// await gives the guest until wait to answer. One that still boots gets no time.
func await(
	ctx context.Context, provider vmprovider.Provider, guest app.Guest, workloadID string,
	wait time.Duration,
) error {
	if provider.Booting(workloadID) {
		return fmt.Errorf("workload %q is %w", workloadID, errBooting)
	}

	err := vmprovider.Await(ctx, guest, wait)
	if err != nil {
		return fmt.Errorf("workload %q: %w", workloadID, err)
	}

	return nil
}

// Exited returns the status of the workload's main process, if that has ended.
func (h Host) Exited(ctx context.Context, workloadID string) (int, bool, error) {
	provider, err := h.openFor(ctx, workloadID)
	if err != nil {
		return 0, false, err
	}

	status, ended, err := provider.Exited(workloadID)

	return status, ended, errors.Join(err)
}

// View describes one local workload.
func (h Host) View(ctx context.Context, workloadID string) (workload.LocalView, error) {
	var view workload.LocalView

	provider, err := h.openFor(ctx, workloadID)
	if err != nil {
		return view, err
	}

	view, err = provider.View(workloadID)
	if err != nil {
		return view, refusal(workloadID, err)
	}

	return view, nil
}

// List describes the local workloads, newest first.
func (h Host) List(ctx context.Context) ([]workload.Local, error) {
	provider, err := h.open(ctx)
	if err != nil {
		return nil, err
	}

	found, skipped, err := provider.List()
	for _, left := range skipped {
		slog.Warn("local workload folder not listed", "folder", left.Dir, "reason", left.Reason)
	}

	return found, errors.Join(err)
}

// Delete stops a local workload whose supervisor runs, or discards one without.
// Either way, its folder and disks are removed.
func (h Host) Delete(ctx context.Context, workloadID string) error {
	provider, err := h.openFor(ctx, workloadID)
	if err != nil {
		return err
	}

	lost, err := provider.Lost(workloadID)
	if err != nil {
		return refusal(workloadID, err)
	}

	if lost {
		err = provider.DiscardLost(workloadID)
		if err != nil {
			return fmt.Errorf("delete workload %q: %w", workloadID, err)
		}

		return nil
	}

	err = stop(ctx, provider, workloadID)
	// The supervisor also ends with the main process, which can be before the kill.
	if err != nil && provider.DiscardLost(workloadID) == nil {
		return nil
	}

	return err
}

// stop ends a workload whose supervisor runs, and removes its folder.
func stop(ctx context.Context, provider vmprovider.Provider, workloadID string) error {
	guest, err := find(provider, workloadID) //nolint:contextcheck // Its watch outlives the caller.
	if err != nil {
		return err
	}

	err = guest.Kill(ctx)
	if err != nil && !errors.Is(err, workload.ErrFilesLeft) {
		return fmt.Errorf("delete workload %q: its supervisor holds its lock and didn't stop, "+
			"so its folder is kept: wait a moment and run the command again: %w", workloadID, err)
	}

	return errors.Join(app.DeletionAdvice(workloadID, err))
}

// open returns the provider of the workloads in the folders of this moment.
func (h Host) open(ctx context.Context) (vmprovider.Provider, error) {
	paths, err := h.Folders(ctx)
	if err != nil {
		var none vmprovider.Provider

		return none, errors.Join(err)
	}

	return local(paths), nil
}

// openFor is open for a command about one workload, which has to be a local one.
func (h Host) openFor(ctx context.Context, workloadID string) (vmprovider.Provider, error) {
	var none vmprovider.Provider

	paths, err := h.Managed(ctx)
	if err != nil {
		return none, errors.Join(err)
	}

	if paths.State != "" {
		_, err = os.Lstat(managed(paths).Folder(workloadID))
		if err == nil {
			return none, fmt.Errorf("workload %q: %w", workloadID, workload.ErrManaged)
		}
	}

	return h.open(ctx)
}

// local is the provider of the local workloads in paths.
func local(paths folders.Folders) vmprovider.Provider {
	var provider vmprovider.Provider

	provider.Assets, provider.State, provider.Logs = paths.Assets, paths.State, paths.Logs
	provider.Cache, provider.Sockets, provider.Link = paths.Cache, paths.Runtime, paths.Link

	return provider
}

// find returns the guest of a workload whose supervisor runs.
//
//nolint:ireturn // The provider returns the Guest port.
func find(provider vmprovider.Provider, workloadID string) (app.Guest, error) {
	lost, err := provider.Lost(workloadID)
	if err != nil {
		return nil, refusal(workloadID, err)
	}

	if lost {
		cause := "its supervisor is gone"

		reason := provider.EndReason(workloadID)
		if reason != nil {
			cause += ": " + reason.Error()
		}

		return nil, fmt.Errorf("workload %q is lost: %s: run "+
			"'afakt workload delete --local %s' to delete it and its data: %w",
			workloadID, cause, workloadID, workload.ErrStopped)
	}

	guest, err := provider.Adopt(workloadID)
	if err != nil {
		return nil, fmt.Errorf("workload %q: %w", workloadID, err)
	}

	return guest, nil
}

// checkExit fails if the main process has ended.
func checkExit(provider vmprovider.Provider, workloadID string) error {
	status, ended, err := provider.Exited(workloadID)
	if ended {
		return fmt.Errorf("workload %q: its main process has ended with status %d: %w",
			workloadID, status, workload.ErrStopped)
	}

	return errors.Join(err)
}

// refusal says why a command can't use the workload with this ID.
func refusal(workloadID string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("no such local workload %q: %w", workloadID, os.ErrNotExist)
	}

	return fmt.Errorf("workload %q: %w", workloadID, err)
}
