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

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	idLabel = "afakt.workload"
	// A new folder gets its boot record well within this.
	recordGrace  = time.Second
	lockAttempts = 20 // A reader holds the lock only for an instant.
)

var (
	errMisfiled      = errors.New("its boot record names a workload that belongs in another folder")
	errNoInstance    = errors.New("it has no record of its instance")
	errBadInstance   = errors.New("its records don't name one instance")
	errNoLock        = errors.New("it has no lock")
	errNoAttempt     = errors.New("it has no record of a boot attempt")
	errNoBootRecord  = errors.New("its boot record is gone, and no process holds its lock")
	errContradiction = errors.New("it contradicts the other records")
	errNotAFolder    = errors.New("it's neither a folder nor a file")
	errOtherInstance = errors.New("the folder holds another instance")
)

// Instances looks at each folder of the workloads from the server, and changes
// nothing.
func (p Provider) Instances(ctx context.Context) workloads.Folders {
	var found workloads.Folders

	entries, err := os.ReadDir(p.State)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		found.Unread = append(found.Unread, fmt.Errorf("folders of workloads: %w", err))
	}

	for _, entry := range entries {
		p.addInstance(ctx, entry, &found)
	}

	return found
}

// addInstance adds what one entry of the folder of the workloads says.
func (p Provider) addInstance(ctx context.Context, entry os.DirEntry, found *workloads.Folders) {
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

	instance, err := p.look(ctx, dir)

	switch {
	case err == nil:
		found.Instances = append(found.Instances, instance)
	case !errors.Is(err, os.ErrNotExist):
		found.Unread = append(found.Unread, fmt.Errorf("folder %s: %w", dir, err))
	}
}

// look reads the records of one folder. It returns [os.ErrNotExist] for a folder
// that's being made or removed.
func (p Provider) look(ctx context.Context, dir string) (workloads.Folder, error) {
	var folder workloads.Folder

	folder.Dir = dir

	// The lock comes first: once nobody holds it, no supervisor writes anymore. A
	// reader keeps it for the whole look, so that no boot begins meanwhile: the
	// records of a new boot would read as those of a failed one.
	lock, held, lockErr := readLock(dir)
	if lock != nil {
		defer func() { _ = lock.Unlock() }()
	}

	// Then the supervisor's records, the last one first, so that none is read
	// without the ones that it follows.
	boot, err := readBootRecords(dir)
	if err != nil {
		return folder, err
	}

	var record intent

	found, err := readRecord(dir, instanceRecord, &record)
	instance := record.ManagedInstance

	switch {
	case err != nil:
		return folder, err
	case !found:
		return folder, withoutInstance(dir)
	case lockErr != nil:
		return folder, lockErr
	case !record.valid():
		return folder, errBadInstance
	}

	folder.InstanceID, folder.Reservation, folder.Held = instance.Instance, instance.Reservation, held

	var booted bool

	folder.WorkloadID, booted, err = p.kind(dir, record, !boot.marked)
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

// withoutInstance is the error of a folder without the record of its instance.
func withoutInstance(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return errors.Join(err)
	}

	if time.Since(info.ModTime()) < recordGrace {
		return os.ErrNotExist
	}

	return errNoInstance
}

// kind returns the ID of the workload in dir, and whether it has a boot record,
// which has to agree that the workload comes from the server. Without one, the
// intent names the workload, and unborn says that nothing has booted.
func (p Provider) kind(dir string, instance intent, unborn bool) (string, bool, error) {
	record, err := readBoot(dir)

	switch {
	case errors.Is(err, os.ErrNotExist) && unborn:
		return instance.Workload, false, p.filed(dir, instance.Workload)
	case errors.Is(err, os.ErrNotExist):
		return "", false, errNoBootRecord
	case err != nil:
		return "", false, err
	case !record.Managed:
		return "", true, errContradiction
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
