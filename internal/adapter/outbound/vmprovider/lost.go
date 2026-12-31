// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// These serve workloads by ID. Unlike worker discovery, they never
// boot a workload, and they remove a folder only when a caller asks.

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/control"
	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/support/guestconn"
)

const (
	idLabel = "afakt.workload"
	// A new folder gets its boot record well within this.
	recordGrace  = time.Second
	lockAttempts = 20 // A reader holds the lock only for an instant.
)

var errHeld = errors.New("a process holds its lock, so nothing was deleted: " +
	"wait a moment and run the command again")

// Lost reports whether a workload's supervisor is gone, and then
// deletes the boot files that a killed one leaves behind. It changes nothing else.
// It returns [os.ErrNotExist] for an unknown ID.
func (p Provider) Lost(workloadID string) (bool, error) {
	dir := p.Folder(workloadID)

	info, err := os.Stat(dir)
	if err != nil {
		return false, errors.Join(err)
	}

	// A launch locks the folder before it writes the record. So a new folder
	// without one is left alone: a probe of its lock could fail the launch.
	record, recordErr := readBoot(dir)

	switch {
	case errors.Is(recordErr, os.ErrNotExist) && time.Since(info.ModTime()) < recordGrace:
		return false, os.ErrNotExist
	case recordErr == nil:
		err = p.holds(record, workloadID)
		if err != nil {
			return false, err
		}
	}

	// A shared lock, so that two readers never see each other as a supervisor.
	lock, err := files.TryLock(filepath.Join(dir, ownerLock), files.Shared)

	switch {
	case errors.Is(err, os.ErrNotExist):
		return true, nil
	case errors.Is(err, files.ErrLocked):
		return false, nil
	case err != nil:
		return false, errors.Join(err)
	}

	// No supervisor can start while the lock is held.
	removeBoot(dir)

	return true, errors.Join(lock.Unlock())
}

// holds says whether a boot record is one of this workload, of the kind that
// this provider keeps.
func (p Provider) holds(record boot, workloadID string) error {
	switch {
	case record.Spec.Labels[idLabel] != workloadID:
		return os.ErrNotExist
	case record.Managed != p.Managed:
		return errKind
	default:
		return nil
	}
}

// removeBoot deletes the boot files in dir, which only a running supervisor needs.
// If some stay, the workload is still as usable as before, and the next call tries
// again.
func removeBoot(dir string) {
	err := discardBoot(dir)
	// ast-grep-ignore: fault-handling-002 -- The workload stays usable, and the next call tries again.
	if err != nil {
		slog.Warn("boot files not deleted", "folder", dir, "reason", err)
	}
}

// discardBoot empties the file with the guest's key, and deletes the boot files.
func discardBoot(dir string) error {
	boot := filepath.Join(dir, bootDir)

	return errors.Join(
		guestconn.DiscardInitrd(filepath.Join(boot, signedInitrd)), os.RemoveAll(boot),
	)
}

// Adopt returns the guest of a running workload. It never boots one.
// The folder stays if the supervisor ends without a kill from this handle.
//
//nolint:ireturn // The provider returns the Guest port.
func (p Provider) Adopt(workloadID string) (app.Guest, error) {
	dir := p.Folder(workloadID)

	lock, err := files.TryLock(filepath.Join(dir, ownerLock), files.Shared)
	if !errors.Is(err, files.ErrLocked) {
		if err == nil {
			err = lock.Unlock()
		}

		return nil, errors.Join(workload.ErrStopped, err)
	}

	record, recordErr := readBoot(dir)
	if recordErr != nil || len(record.Key) != control.KeySize ||
		record.Spec.Labels[idLabel] != workloadID {
		return nil, errors.Join(workload.ErrStopped, recordErr)
	}

	handle := new(guest)
	handle.dir, handle.key, handle.done = dir, record.Key, make(chan struct{})
	handle.keep.Store(true)

	handle.logPath = p.supervisorLog(dir)
	if record.Socket != "" {
		handle.socket = p.controlSocket(dir)
	}

	// The open file outlasts a supervisor that deletes its own log. Without a log,
	// nobody learns why the workload ended.
	log, _ := os.Open(handle.logPath)
	go handle.watch(dir, log)

	return handle, nil
}

// EndReason says why a lost workload ended, or nil if its log doesn't.
func (p Provider) EndReason(workloadID string) error {
	log, err := os.Open(p.supervisorLog(p.Folder(workloadID)))
	if err != nil {
		return nil // A log that nobody can read has no reason.
	}

	defer func() { _ = log.Close() }()

	return endReason(log)
}

// Booting reports whether a workload that [Provider.Adopt] returned has yet to
// listen for commands. Its supervisor removes and then makes the socket.
func (p Provider) Booting(workloadID string) bool {
	dir := p.Folder(workloadID)
	path := filepath.Join(dir, "control")

	if record, _ := readBoot(dir); record.Socket != "" {
		path = p.controlSocket(dir)
	}

	_, err := os.Lstat(path)

	return errors.Is(err, os.ErrNotExist)
}

// watch waits for the supervisor to drop its lock. Only a kill that this handle
// asked for removes the folder: otherwise, its disks may be the only copy.
func (handle *guest) watch(dir string, log *os.File) {
	path := filepath.Join(dir, ownerLock)
	lock, err := files.WaitLock(context.Background(), path, files.Exclusive)

	handle.failure = endReason(log)
	_ = log.Close()

	if err == nil {
		handle.removeFiles(dir)

		// The lock goes first: whoever sees the guest done can read the folder's
		// state. A close alone leaves it held while a fork still shares the file.
		_ = lock.Unlock()
	}

	close(handle.done)
}

// DiscardLost removes the folder and the disks of a lost workload. It
// refuses while a supervisor holds the lock, and holds the lock as it removes.
func (p Provider) DiscardLost(workloadID string) error {
	if p.Managed {
		return workload.ErrManaged
	}

	lost, err := p.Lost(workloadID)
	if err != nil {
		return err
	}

	if !lost {
		return errHeld
	}

	dir := p.Folder(workloadID)

	lock, err := lockPastReaders(filepath.Join(dir, ownerLock))
	if errors.Is(err, files.ErrLocked) {
		return errHeld
	}

	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = lock.Unlock() }()

	return removeLocal(dir, p.supervisorLog(dir), p.controlSocket(dir))
}

// discardAbandoned removes the lost workloads whose callers wanted none of them,
// such as one of a caller that died while it fetched the images.
func (p Provider) discardAbandoned() {
	entries, _ := os.ReadDir(p.State) // Without the folder, there's nothing to remove.
	for _, entry := range entries {
		dir := filepath.Join(p.State, entry.Name())

		record, err := readBoot(dir)
		if err != nil || record.Client == nil || !record.Client.Remove {
			continue
		}

		err = p.DiscardLost(record.Spec.Labels[idLabel]) // It refuses a held lock.
		// ast-grep-ignore: fault-handling-002 -- The workload stays listed, and the next run tries again.
		if err != nil && !errors.Is(err, errHeld) {
			slog.Warn("abandoned workload not removed", "folder", dir, "reason", err)
		}
	}
}

// removeLocal removes the log after the other files, so that a supervisor can
// still log which of those stayed. The folder goes last: while anything stays,
// the workload's ID still finds it, and the next deletion removes the rest.
func removeLocal(dir, log, socket string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}

	err = cmp.Or(err, discardBoot(dir))

	for _, entry := range entries {
		if entry.Name() != filepath.Base(log) {
			err = cmp.Or(err, os.RemoveAll(filepath.Join(dir, entry.Name())))
		}
	}

	if err != nil {
		return errors.Join(err)
	}

	if socket != "" {
		_ = os.Remove(socket)
		_ = os.Remove(filepath.Dir(socket))
	}

	err = os.Remove(log)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.Join(err)
	}

	return errors.Join(os.RemoveAll(dir))
}
