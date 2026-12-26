// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider

// These serve unmanaged workloads by ID. Unlike worker discovery, they never
// boot a workload, and they remove a folder only when a caller asks.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/guestconn"
)

const (
	idLabel = "afakt.workload"
	// A new folder gets its boot record well within this.
	recordGrace  = time.Second
	workerWait   = 2 * time.Minute
	lockAttempts = 20 // A reader holds the lock only for an instant.
)

var (
	errManaged = errors.New("a worker manages this workload, so leave it to that worker: " +
		"--local commands take only the IDs that 'afakt workload create --local' prints")
	errHeld = errors.New("a process holds its lock, so nothing was deleted: " +
		"wait a moment and run the command again")
)

// WaitWorker waits for a previous supervisor before this worker polls Temporal.
func (p Provider) WaitWorker(ctx context.Context, log func(string, ...any), name string) error {
	path := p.workerLock(name)

	workloadID, err := fs.ReadFile(os.DirFS(p.State), filepath.Base(path))
	if errors.Is(err, os.ErrNotExist) {
		return errors.Join(os.MkdirAll(p.State, privateDir), files.Create(path))
	}

	log("worker slot check", "workload", string(workloadID))

	wait, cancel := context.WithTimeout(ctx, workerWait)
	defer cancel()

	lock, err := host.New().WaitLock(wait, path, files.Exclusive)
	if err != nil {
		return fmt.Errorf("clear slot with 'afakt workload delete --local %s': %w", workloadID, err)
	}

	return errors.Join(lock.Unlock())
}

// Lost reports whether an unmanaged workload's supervisor is gone, and then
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
	case record.Managed:
		return false, errManaged
	case recordErr == nil && record.Spec.Labels[idLabel] != workloadID:
		return false, os.ErrNotExist
	}

	// A shared lock, so that two readers never see each other as a supervisor.
	lock, err := host.New().TryLock(filepath.Join(dir, ownerLock), files.Shared)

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

// Adopt returns the guest of a running unmanaged workload. It never boots one.
// The folder stays if the supervisor ends without a kill from this handle.
//
//nolint:ireturn // The provider returns the Guest port.
func (p Provider) Adopt(ctx context.Context, workloadID string) (port.Guest, error) {
	dir := p.Folder(workloadID)

	lock, err := host.New().TryLock(filepath.Join(dir, ownerLock), files.Shared)
	if !errors.Is(err, files.ErrLocked) {
		if err == nil {
			err = lock.Unlock()
		}

		return nil, errors.Join(workload.ErrStopped, err)
	}

	record, recordErr := readBoot(dir)
	if recordErr != nil || record.Managed ||
		len(record.Key) != control.KeySize || record.Spec.Labels[idLabel] != workloadID {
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
	go handle.watch(context.WithoutCancel(ctx), dir, log)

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
func (handle *guest) watch(ctx context.Context, dir string, log *os.File) {
	lock, err := host.New().WaitLock(ctx, filepath.Join(dir, ownerLock), files.Exclusive)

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

// removeFiles removes the boot assets, which a killed supervisor leaves. Without a
// manager, it removes the whole directory, unless that's to be kept and no kill
// asked for it.
func (handle *guest) removeFiles(dir string) {
	if handle.owner.Generation != 0 {
		_ = os.Remove(filepath.Join(dir, "control")) // A killed supervisor leaves it too.
	} else if !handle.keepsFiles() {
		handle.left = removeLocal(dir, handle.logPath, handle.socket)

		return
	}

	removeBoot(dir)
}

func (handle *guest) keepsFiles() bool {
	if handle.kills.Load() > 0 || handle.remove {
		return false
	}

	if handle.keep.Load() {
		return true
	}

	_, exited, _ := readExit(handle.dir)

	return exited
}

// DiscardLost removes the folder and the disks of a lost unmanaged workload. It
// refuses while a supervisor holds the lock, and holds the lock as it removes.
func (p Provider) DiscardLost(workloadID string) error {
	lost, err := p.Lost(workloadID)
	if err != nil {
		return err
	}

	if !lost {
		return errHeld
	}

	dir := p.Folder(workloadID)

	path := filepath.Join(dir, ownerLock)

	err = files.Create(path)
	if err != nil {
		return errors.Join(err)
	}

	lock, err := host.New().TryLock(path, files.Exclusive)
	for range lockAttempts {
		if !errors.Is(err, files.ErrLocked) {
			break
		}

		time.Sleep(retryDelay)

		lock, err = host.New().TryLock(path, files.Exclusive)
	}

	if errors.Is(err, files.ErrLocked) {
		return errHeld
	}

	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = lock.Unlock() }()

	_, err = os.Lstat(filepath.Join(dir, "managed"))
	if !errors.Is(err, os.ErrNotExist) {
		return errManaged
	}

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

func (p Provider) workerLock(name string) string { return filepath.Join(p.State, ".worker-"+name) }

// startSupervisor keeps the named worker's slot locked across a worker crash.
// The supervisor inherits the slot after the owner lock and attachment pipe.
func (p Provider) startSupervisor(cmd *exec.Cmd, lock files.Lock, workloadID string) error {
	lock.ShareWith(cmd)

	if p.client != nil {
		cmd.ExtraFiles = append(cmd.ExtraFiles, p.life)
	}

	if p.client != nil && p.client.Worker != "" {
		slot, err := host.New().TryLock(p.workerLock(p.client.Worker), files.Exclusive)
		if err != nil {
			return fmt.Errorf("reserve worker slot: %w", err)
		}

		defer func() { _ = slot.Close() }()

		err = os.WriteFile(p.workerLock(p.client.Worker), []byte(workloadID), privateFile)
		if err != nil {
			return fmt.Errorf("record worker workload: %w", err)
		}

		slot.ShareWith(cmd)
	}

	return errors.Join(cmd.Start())
}
