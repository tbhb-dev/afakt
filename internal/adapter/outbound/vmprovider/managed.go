// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// These are for the folders of the workloads from the server. A named worker reads
// them to say what it has, also after a restart.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

var (
	errKind = errors.New(
		"its boot record says it's the other kind, local or from the server",
	)
	errManagedLaunch = errors.New("a workload from the server boots only from its start")
	errNoStart       = errors.New("it has no record of its start")
	errBadStart      = errors.New("its records don't name one start")
	errNoLock        = errors.New("it has no lock")
	errNoAttempt     = errors.New("it has no record of a boot attempt")
	errNoBootRecord  = errors.New("its boot record is gone, and no process holds its lock")
	errContradiction = errors.New("it contradicts the other records")
	errNotAFolder    = errors.New("it's neither a folder nor a file")
	errOtherStart    = errors.New("the folder holds another start")
)

// Starts looks at each folder of the workloads from the server, and changes
// nothing.
func (p Provider) Starts(ctx context.Context) worker.Folders {
	var found worker.Folders

	entries, err := os.ReadDir(p.State)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		found.Unread = append(found.Unread, fmt.Errorf("folders of workloads: %w", err))
	}

	for _, entry := range entries {
		p.addStart(ctx, entry, &found)
	}

	return found
}

// addStart adds what one entry of the folder of the workloads says.
func (p Provider) addStart(ctx context.Context, entry os.DirEntry, found *worker.Folders) {
	dir := filepath.Join(p.State, entry.Name())

	switch {
	case entry.IsDir() && strings.HasPrefix(entry.Name(), partFolder):
		return
	case entry.IsDir():
	case entry.Type()&fs.ModeSymlink != 0:
		found.Unread = append(found.Unread, fmt.Errorf("folder %s: %w", dir, errNotAFolder))

		return
	default: // A log, or a file that isn't ours.
		return
	}

	start, err := p.look(ctx, dir)

	switch {
	case err == nil:
		found.Starts = append(found.Starts, start)
	case !errors.Is(err, os.ErrNotExist):
		found.Unread = append(found.Unread, fmt.Errorf("folder %s: %w", dir, err))
	}
}

// look reads the records of one folder. It returns [os.ErrNotExist] for a folder
// that's being made or removed.
func (p Provider) look(ctx context.Context, dir string) (worker.Folder, error) {
	var folder worker.Folder

	folder.Dir = dir

	// The lock comes first: once nobody holds it, no supervisor writes anymore.
	held, lockErr := isHeld(dir)

	// Then the supervisor's records, the last one first, so that none is read
	// without the ones that it follows.
	boot, err := readBootRecords(dir)
	if err != nil {
		return folder, err
	}

	var record intent

	found, err := readRecord(dir, startRecord, &record)
	start := record.ManagedStart

	switch {
	case err != nil:
		return folder, err
	case !found:
		return folder, withoutStart(dir)
	case lockErr != nil:
		return folder, lockErr
	case !start.valid():
		return folder, errBadStart
	}

	folder.StartID, folder.Reservation, folder.Held = start.Start, start.Reservation, held

	var booted bool

	folder.WorkloadID, booted, err = p.kind(dir, record, held || !boot.marked)
	if err != nil {
		return folder, err
	}

	err = readHost(dir, record, booted, boot, &folder)
	if err != nil {
		return folder, err
	}

	if !held {
		folder.Gone, err = gone(ctx, dir)
	}

	return folder, err
}

// withoutStart is the error of a folder without the record of its start.
func withoutStart(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return errors.Join(err)
	}

	if time.Since(info.ModTime()) < recordGrace {
		return os.ErrNotExist
	}

	return errNoStart
}

// kind returns the ID of the workload in dir, and whether it has a boot record,
// which has to agree that the workload comes from the server. Without one, the
// intent names the workload, and unborn says that nothing has booted.
func (p Provider) kind(dir string, start intent, unborn bool) (string, bool, error) {
	record, err := readBoot(dir)

	switch {
	case errors.Is(err, os.ErrNotExist) && unborn && start.Workload != "":
		return start.Workload, false, p.filed(dir, start.Workload)
	case errors.Is(err, os.ErrNotExist) && unborn:
		return "", false, p.unnamed(dir)
	case errors.Is(err, os.ErrNotExist):
		return "", false, errNoBootRecord
	case err != nil:
		return "", false, err
	case !record.Managed:
		return "", true, errKind
	}

	workloadID := record.Spec.Labels[idLabel]

	return workloadID, true, p.filed(dir, workloadID)
}

// filed checks that dir is the folder of the workload with this ID.
func (p Provider) filed(dir, workloadID string) error {
	if p.Folder(workloadID) != dir {
		return errMisfiled
	}

	return nil
}

// unnamed is the error of a folder that nothing names a workload for. A launch
// that holds the lock may not have written its boot record yet.
func (p Provider) unnamed(dir string) error {
	held, err := isHeld(dir)
	if err == nil && !held {
		err = errNoBootRecord
	}

	return err
}
