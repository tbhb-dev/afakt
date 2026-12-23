// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// These serve unmanaged workloads by ID. Unlike worker discovery, they never
// boot a workload, and they remove a folder only when a caller asks.

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	idLabel = "afakt.workload"
	// A new folder gets its boot record well within this.
	recordGrace  = time.Second
	lockAttempts = 20 // A reader holds the lock only for an instant.
)

var (
	errManaged = errors.New("a worker manages this workload, so leave it to that worker: " +
		"--local commands take only the IDs that 'afakt workload create --local' prints")
	errHeld = errors.New("a process holds its lock, so nothing was deleted: " +
		"wait a moment and run the command again")
)

// Lost reports whether an unmanaged workload's supervisor is gone. It returns
// [os.ErrNotExist] for an unknown ID, and it changes nothing.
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

	//nolint:gosec // The owner lock lives in the private workload directory.
	lock, err := os.Open(filepath.Join(dir, "owner"))
	if errors.Is(err, os.ErrNotExist) {
		return true, nil
	}

	if err != nil {
		return false, errors.Join(err)
	}

	defer func() { _ = lock.Close() }()

	// A shared lock, so that two readers never see each other as a supervisor.
	err = unix.Flock(int(lock.Fd()), unix.LOCK_SH|unix.LOCK_NB)
	if errors.Is(err, unix.EWOULDBLOCK) {
		return false, nil
	}

	return err == nil, errors.Join(err)
}

// Adopt returns the guest of a running unmanaged workload. It never boots one.
// The folder stays if the supervisor ends without a stop from this handle.
//
//nolint:ireturn // The provider returns the Guest port.
func (p Provider) Adopt(workloadID string) (port.Guest, error) {
	dir := p.Folder(workloadID)

	//nolint:gosec // The owner lock lives in the private workload directory.
	lock, err := os.Open(filepath.Join(dir, "owner"))
	if err != nil {
		return nil, errors.Join(workload.ErrStopped, err)
	}

	err = unix.Flock(int(lock.Fd()), unix.LOCK_SH|unix.LOCK_NB)

	record, recordErr := readBoot(dir)
	if !errors.Is(err, unix.EWOULDBLOCK) || recordErr != nil || record.Managed ||
		len(record.Key) != control.KeySize || record.Spec.Labels[idLabel] != workloadID {
		_ = lock.Close()

		return nil, errors.Join(workload.ErrStopped, recordErr)
	}

	handle := new(guest)
	handle.dir, handle.key, handle.done = dir, record.Key, make(chan struct{})

	handle.logPath = p.supervisorLog(dir)
	if record.Socket != "" {
		handle.socket = p.controlSocket(dir)
	}

	go handle.watch(dir, lock)

	return handle, nil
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

// watch waits for the supervisor to drop its lock. Only a stop that this handle
// asked for removes the folder: after a crash, its disks may be the only copy.
func (handle *guest) watch(dir string, lock *os.File) {
	if unix.Flock(int(lock.Fd()), unix.LOCK_EX) == nil && handle.stops.Load() > 0 {
		handle.removeFiles(dir)
	}

	// The lock goes first: whoever sees the guest done can read the folder's
	// state. A close alone leaves it held while a fork still shares the file.
	_ = unix.Flock(int(lock.Fd()), unix.LOCK_UN)
	_ = lock.Close()

	close(handle.done)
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

	//nolint:gosec // The owner lock lives in the private workload directory.
	lock, err := os.OpenFile(filepath.Join(dir, "owner"), os.O_CREATE|os.O_RDWR, privateFile)
	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = lock.Close() }()

	for range lockAttempts {
		err = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if !errors.Is(err, unix.EWOULDBLOCK) {
			break
		}

		time.Sleep(retryDelay)
	}

	if errors.Is(err, unix.EWOULDBLOCK) {
		return errHeld
	}

	if err != nil {
		return errors.Join(err)
	}

	_, err = os.Lstat(filepath.Join(dir, "managed"))
	if !errors.Is(err, os.ErrNotExist) {
		return errManaged
	}

	return removeLocal(dir, p.supervisorLog(dir), p.controlSocket(dir))
}

func removeLocal(dir, log, socket string) error {
	err := os.RemoveAll(dir)
	if err != nil {
		return errors.Join(err)
	}

	if socket != "" {
		_ = os.Remove(socket)
		_ = os.Remove(filepath.Dir(socket))
	}

	err = os.Remove(log)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return errors.Join(err)
}
