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
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/process"
)

var (
	errKind = errors.New(
		"its boot record says it's the other kind, local or from the server",
	)
	errStartKind     = errors.New("only a workload from the server has a start, and it needs one")
	errNoStart       = errors.New("it has no record of its start")
	errBadStart      = errors.New("its records don't name one start")
	errNoLock        = errors.New("it has no lock")
	errNoBootRecord  = errors.New("its boot record is gone, and no process holds its lock")
	errContradiction = errors.New("it contradicts the other records")
	errNotAFolder    = errors.New("it's neither a folder nor a file")
	errOtherStart    = errors.New("the folder holds another start")
)

// RunStart is [Provider.Run] for the workload of a start from the server, in the
// folders of those. It ends with its caller as Run's does, and its files stay in
// every case.
func (p Provider) RunStart(
	ctx context.Context, spec workload.WorkloadSpec, start ManagedStart,
) (*Attached, error) {
	if !p.Managed || !start.valid() {
		return nil, errStartKind
	}

	p.managedStart = &start

	return p.Run(ctx, spec, Client{Remove: false})
}

// recordStart writes the start into the new folder dir of a workload from the
// server, before anything boots there.
func (p Provider) recordStart(dir string) error {
	if !p.Managed {
		return nil
	}

	for _, folder := range []string{p.State, p.Logs} {
		if folder == "" {
			continue
		}

		err := files.MakePrivate(folder)
		if err != nil {
			return errors.Join(err)
		}
	}

	// The new folder has to last too.
	err := files.SyncFolder(p.State)
	if err != nil {
		return errors.Join(err)
	}

	return writeRecord(p.records, dir, startRecord, p.managedStart)
}

// Starts looks at each folder of the workloads from the server, and changes
// nothing.
func (p Provider) Starts(ctx context.Context) worker.Folders {
	var found worker.Folders

	entries, err := os.ReadDir(p.State)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		found.Unread = append(found.Unread, fmt.Errorf("folders of workloads: %w", err))
	}

	for _, entry := range entries {
		dir := filepath.Join(p.State, entry.Name())

		switch {
		case entry.IsDir():
		case entry.Type().IsRegular(): // A log, or a file that isn't ours.
			continue
		case entry.Type()&fs.ModeSymlink != 0:
			found.Unread = append(found.Unread, fmt.Errorf("folder %s: %w", dir, errNotAFolder))

			continue
		default:
			continue
		}

		start, err := p.look(ctx, dir)

		switch {
		case err == nil:
			found.Starts = append(found.Starts, start)
		case !errors.Is(err, os.ErrNotExist):
			found.Unread = append(found.Unread, fmt.Errorf("folder %s: %w", dir, err))
		}
	}

	return found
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

	var start ManagedStart

	found, err := readRecord(dir, startRecord, &start)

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

	folder.WorkloadID, err = p.kind(dir, held)
	if err != nil {
		return folder, err
	}

	err = boot.fill(&folder, start)
	if err != nil {
		return folder, err
	}

	folder.Answer, err = readAnswer(dir, start)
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

// kind checks that the boot record agrees that the workload in dir comes from the
// server, and returns its ID. A launch that holds the lock may not have written
// one yet.
func (p Provider) kind(dir string, held bool) (string, error) {
	record, err := readBoot(dir)

	switch {
	case errors.Is(err, os.ErrNotExist) && held:
		return "", nil
	case errors.Is(err, os.ErrNotExist):
		return "", errNoBootRecord
	case err != nil:
		return "", err
	case !record.Managed:
		return "", errKind
	}

	workloadID := record.Spec.Labels[idLabel]
	if p.Folder(workloadID) != dir {
		return "", errMisfiled
	}

	return workloadID, nil
}

// bootRecords are the records that a supervisor writes.
type bootRecords struct {
	dir                      string
	finished                 exitRecord
	started                  startTime
	marker                   marked
	hasEnd, hasStart, marked bool
}

func readBootRecords(dir string) (bootRecords, error) {
	var (
		records               bootRecords
		endErr, startErr, err error
	)

	records.dir = dir
	records.hasEnd, endErr = readRecord(dir, finishedRecord, &records.finished)
	records.hasStart, startErr = readRecord(dir, startedRecord, &records.started)
	records.marked, err = readRecord(dir, markerRecord, &records.marker)

	return records, errors.Join(endErr, startErr, err)
}

// fill adds what the records say about the start to folder. It refuses records
// that contradict each other, such as an exit of another boot.
func (b bootRecords) fill(folder *worker.Folder, start ManagedStart) error {
	if b.marked && folder.WorkloadID == "" {
		return errNoBootRecord // It's there before any supervisor.
	}

	wrong := b.contradiction(start)
	if wrong != "" {
		return fmt.Errorf("record %s: %w", filepath.Join(b.dir, wrong), errContradiction)
	}

	folder.Marker = b.marked
	if b.hasStart {
		folder.StartedAt = b.started.At
	}

	if b.hasEnd {
		folder.ExitCode, folder.FinishedAt = &b.finished.Code, b.finished.At
	}

	return nil
}

// contradiction names a record that contradicts another one, if there is one.
func (b bootRecords) contradiction(start ManagedStart) string {
	switch {
	case b.marked && !b.marksBoot(start):
		return markerRecord
	case b.hasStart && (!b.marked || b.started.marked != b.marker || b.started.At.IsZero()):
		return startedRecord
	case b.hasEnd && !b.endsStart():
		return finishedRecord
	default:
		return ""
	}
}

// marksBoot says whether the marker is one of a boot of this start.
func (b bootRecords) marksBoot(start ManagedStart) bool {
	return b.marker.ManagedStart == start && b.marker.Boot != ""
}

// endsStart says whether the exit is one of the boot that started.
func (b bootRecords) endsStart() bool {
	const highest = 255 // The highest exit status.

	return b.hasStart && b.finished.marked == b.marker && !b.finished.At.IsZero() &&
		b.finished.Code >= 0 && b.finished.Code <= highest
}

func readAnswer(dir string, start ManagedStart) (string, error) {
	var record answered

	found, err := readRecord(dir, answerRecord, &record)
	if err != nil || !found {
		return "", err
	}

	if record.ManagedStart != start || record.Answer == "" {
		return "", fmt.Errorf("record %s: %w", filepath.Join(dir, answerRecord), errBadStart)
	}

	return record.Answer, nil
}

// isHeld reports whether a supervisor or a launch holds the lock of dir.
func isHeld(dir string) (bool, error) {
	// A shared lock, so that two readers never see each other as a supervisor.
	lock, err := files.TryLock(filepath.Join(dir, ownerLock), files.Shared)

	switch {
	case errors.Is(err, files.ErrLocked):
		return true, nil
	case errors.Is(err, os.ErrNotExist):
		return false, errNoLock
	case err != nil:
		return false, errors.Join(err)
	}

	return false, errors.Join(lock.Unlock())
}

// gone reports whether the virtual machine of the folder dir, whose lock nobody
// holds, is proven gone. It ends with its supervisor, so the process that the
// folder names no longer runs, and the files of its boot are deleted.
func gone(ctx context.Context, dir string) (bool, error) {
	_, err := os.Lstat(filepath.Join(dir, bootDir))
	if !errors.Is(err, os.ErrNotExist) {
		return false, errors.Join(err)
	}

	data, err := os.ReadFile(filepath.Clean(filepath.Join(dir, processRecord)))
	if errors.Is(err, os.ErrNotExist) {
		return true, nil // No supervisor started.
	}

	if err != nil {
		return false, errors.Join(err)
	}

	var pid int

	// A crash can leave the record empty, and then only the lock says.
	_, _ = fmt.Sscan(string(data), &pid)
	if pid <= 1 {
		return true, nil
	}

	current, err := process.Identity(ctx, pid)
	if errors.Is(err, process.ErrGone) {
		return true, nil
	}

	return err == nil && current != string(data), errors.Join(err)
}

// Clean deletes the files that the supervisor of a dead start has left. It fails
// while one runs.
func (p Provider) Clean(dir string) error {
	lock, err := files.TryLock(filepath.Join(dir, ownerLock), files.Shared)
	if err != nil {
		return errors.Join(err)
	}

	return errors.Join(discardBoot(dir), lock.Unlock())
}

// Answered records the server's last word about the start in the folder dir.
func (p Provider) Answered(start worker.Folder, answer string) error {
	var record answered

	found, err := readRecord(start.Dir, startRecord, &record.ManagedStart)
	if err != nil {
		return err
	}

	if !found || record.Start != start.StartID || record.Reservation != start.Reservation {
		return fmt.Errorf("folder %s: %w", start.Dir, errOtherStart)
	}

	record.Answer = answer

	return writeRecord(p.records, start.Dir, answerRecord, record)
}
