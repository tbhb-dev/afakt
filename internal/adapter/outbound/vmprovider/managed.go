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
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/process"
)

var (
	errKind = errors.New(
		"its boot record says it's the other kind, local or from the server",
	)
	errManagedLaunch = errors.New("no workload from the server can be launched yet")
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

// readClaim adds how far the claim of the start has come.
func readClaim(
	dir string, start intent, booted bool, marker marked, folder *worker.Folder,
) error {
	var record claimed

	found, err := readRecord(dir, claimRecord, &record)

	switch {
	case err != nil:
		return err
	case found && record.ManagedStart != start.ManagedStart:
		return fmt.Errorf("record %s of %s: %w", claimRecord, dir, errContradiction)
	}

	// An intent to claim names its workload.
	folder.Unclaimed = !found && !booted && start.Workload != ""

	booting, err := begun(dir, start, found, marker)
	if err != nil {
		return err
	}

	folder.Claimed = found && record.Ended == ""
	folder.Unbooted = folder.Claimed && !booting && !folder.Marker

	return nil
}

// begun says whether a boot of the start has begun. An attempt agrees with the
// marker, and follows the answer to a claim.
func begun(dir string, start intent, claimed bool, marker marked) (bool, error) {
	var attempt marked

	found, err := readRecord(dir, attemptRecord, &attempt)
	if err != nil || !found {
		return false, err
	}

	var none marked

	unmarked := marker == none
	if attempt.ManagedStart != start.ManagedStart || !unmarked && attempt != marker ||
		!claimed && start.Workload != "" {
		return true, fmt.Errorf("record %s of %s: %w", attemptRecord, dir, errContradiction)
	}

	return true, nil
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

// readHost adds what the supervisor, the host and the server have said about
// the start.
func readHost(
	dir string, record intent, booted bool, boot bootRecords, folder *worker.Folder,
) error {
	start := record.ManagedStart

	err := boot.fill(folder, start)
	if err == nil {
		err = readClaim(dir, record, booted, boot.marker, folder)
	}

	if err != nil {
		return err
	}

	return readSaid(dir, start, folder)
}

// readSaid adds what the host and the server have said about the start.
func readSaid(dir string, start ManagedStart, folder *worker.Folder) error {
	var causeErr, answerErr error

	folder.Cause, causeErr = readCause(dir, start)
	folder.Answer, answerErr = readAnswer(dir, start)

	return errors.Join(causeErr, answerErr)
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
	var (
		record answered
		err    error
	)

	record.ManagedStart, err = startOf(start)
	if err != nil {
		return err
	}

	record.Answer = answer

	return writeRecord(p.records, start.Dir, answerRecord, record)
}

// startOf reads the start that the folder of start is for, and refuses another
// one, such as after a later reservation has taken the folder.
func startOf(start worker.Folder) (ManagedStart, error) {
	var record intent

	found, err := readRecord(start.Dir, startRecord, &record)
	if err != nil {
		return record.ManagedStart, err
	}

	if !found || record.Start != start.StartID || record.Reservation != start.Reservation {
		return record.ManagedStart, fmt.Errorf("folder %s: %w", start.Dir, errOtherStart)
	}

	return record.ManagedStart, nil
}
