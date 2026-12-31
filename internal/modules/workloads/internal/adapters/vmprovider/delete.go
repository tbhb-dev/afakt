// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// These remove the files of a workload from the server, for its named worker.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

// deletedFolder starts the name of a workload's folder whose files are being
// removed. No listing of workloads reads such a folder, so one that stays half
// removed doesn't keep the worker from other work.
const deletedFolder = ".deleted-"

var errStillRuns = errors.New("the workload's virtual machine isn't proven gone")

// Delete removes every file that the worker and the supervisor hold for the
// workload: its folder with the disks, the records, the input and the output, its
// log and its control socket. As at every deletion, the log of a failed boot and
// the log of the guest's connections stay. A workload without files is no error.
//
// It returns an error, and removes nothing, while the workload's virtual machine
// isn't proven gone. Files that can't be removed are no error: it returns where
// they are.
func (p Provider) Delete(ctx context.Context, workloadID string) (*workloads.FilesLeft, error) {
	dir := p.Folder(workloadID)
	moved := filepath.Join(p.State, deletedFolder+filepath.Base(dir))

	err := p.moveAside(ctx, dir, moved)
	if errors.Is(err, errStillRuns) {
		return nil, fmt.Errorf("folder %s: %w", dir, err)
	}

	if err != nil {
		return filesLeft(dir, err), nil
	}

	path, err := p.removeSocket(dir)
	if err != nil {
		return filesLeft(path, err), nil
	}

	err = os.RemoveAll(moved)
	if err != nil {
		return filesLeft(moved, err), nil
	}

	// The log goes last, after the files that it can tell of. Without a folder for
	// logs, it was in the workload's own.
	log := p.supervisorLog(dir)

	err = os.Remove(log)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return filesLeft(log, err), nil
	}

	var none *workloads.FilesLeft

	return none, nil
}

// removeSocket removes the control socket of the folder dir and the socket's own
// folder. On a failure, it also returns which of them is still there.
func (p Provider) removeSocket(dir string) (string, error) {
	socket := p.controlSocket(dir)
	if socket == "" {
		return "", nil
	}

	for _, path := range []string{socket, filepath.Dir(socket)} {
		err := os.Remove(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return path, errors.Join(err)
		}
	}

	return "", nil
}

// moveAside renames the folder dir of a workload to moved, once nothing can use it
// anymore. It does nothing without a folder.
func (p Provider) moveAside(ctx context.Context, dir, moved string) error {
	_, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return errors.Join(err)
	}

	err = proveGone(ctx, dir)
	if err != nil {
		return err
	}

	// It empties the file with the guest's key first.
	err = discardBoot(dir)
	if err == nil {
		// What an earlier try moved there is of the same workload.
		err = os.RemoveAll(moved)
	}

	if err == nil {
		err = os.Rename(dir, moved)
	}

	if err != nil {
		return errors.Join(err)
	}

	return errors.Join(files.SyncFolder(p.State))
}

// proveGone returns errStillRuns unless nothing runs the virtual machine of the
// workload in the folder dir.
func proveGone(ctx context.Context, dir string) error {
	lock, taken, err := takeFolder(dir)
	if err != nil {
		return err
	}

	if !taken || lock == nil { // The second test is for the nil analyzer.
		return errStillRuns
	}

	// The lock goes before the rename, which Windows refuses for an open file. Only
	// this worker starts a supervisor, and it starts none for a deleted workload.
	gone, err := supervisorGone(ctx, dir)

	err = errors.Join(err, lock.Unlock())

	switch {
	case err != nil:
		return err
	case !gone:
		return errStillRuns
	}

	return nil
}

// filesLeft says where files are left, and why, within what a message may have.
func filesLeft(path string, cause error) *workloads.FilesLeft {
	return &workloads.FilesLeft{
		Path:   within(path, workloads.MaxLeftPath),
		Reason: within(cause.Error(), workloads.MaxLeftReason),
	}
}

// within is text as valid UTF-8 of at most limit bytes.
func within(text string, limit int) string {
	text = strings.ToValidUTF8(text, "?")
	if len(text) <= limit {
		return text
	}

	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}

	return text[:limit]
}
