// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

// These read what the records of an instance from the server say, and refuse ones
// that contradict each other.

// readClaim adds how far the claim of the instance has come.
func readClaim(
	dir string, instance intent, recorded bool, marker marked, folder *workloads.Folder,
) error {
	var record claimed

	found, err := readRecord(dir, claimRecord, &record)

	switch {
	case err != nil:
		return err
	case found && record.ManagedInstance != instance.ManagedInstance:
		return fmt.Errorf("record %s of %s: %w", claimRecord, dir, errContradiction)
	}

	// An intent to claim names its workload.
	folder.Unclaimed = !found && !recorded

	boots, err := bootsOf(dir, instance, found, marker)
	if err != nil {
		return err
	}

	folder.Claimed = found && record.Ended == ""
	folder.Deadline, folder.ExpiresAt = record.Deadline, record.ExpiresAt
	folder.StdinContent = record.StdinContent

	// The file appears only once it's whole.
	_, noInput := os.Lstat(filepath.Join(dir, inputFile))
	folder.HasInput = noInput == nil
	countedBoots(folder, boots)

	return nil
}

// countedBoots adds what the count of boots leaves of the instance.
func countedBoots(folder *workloads.Folder, boots int) {
	folder.BootsSpent = boots == maxBoots
	// A boot that's under way holds the lock. Once nobody does, a boot without a
	// marker has failed, and the next one is due.
	folder.Unbooted = folder.Claimed && !folder.Marker && !folder.BootsSpent &&
		(boots == 0 || !folder.Held)
}

// bootsOf returns how many boots of the instance have begun. The record of the
// latest one agrees with the marker, and follows the answer to a claim.
func bootsOf(dir string, instance intent, claimed bool, marker marked) (int, error) {
	latest, found, err := readAttempted(dir, instance.ManagedInstance)
	if err != nil || !found {
		return 0, err
	}

	var none marked

	if marker != none && latest.marked != marker || !claimed {
		return 0, fmt.Errorf("record %s of %s: %w", attemptRecord, dir, errContradiction)
	}

	return latest.Number, nil
}

// ranToEnd says whether dir has a complete record of how the main process of
// its instance and its latest boot ended by itself.
func ranToEnd(dir string) bool {
	var record intent

	_, instanceErr := readRecord(dir, instanceRecord, &record)
	boot, err := readBootRecords(dir)
	attempt, attemptErr := readAttempt(dir, record.ManagedInstance)

	return errors.Join(instanceErr, err, attemptErr) == nil && boot.hasEnd && !boot.finished.Lost &&
		boot.contradiction(record.ManagedInstance) == "" && boot.marker == attempt.marked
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

// fill adds what the records say about the instance to folder. It refuses records
// that contradict each other, such as an exit of another boot.
func (b bootRecords) fill(folder *workloads.Folder, instance ManagedInstance) error {
	wrong := b.contradiction(instance)
	if wrong != "" {
		return fmt.Errorf("record %s: %w", filepath.Join(b.dir, wrong), errContradiction)
	}

	folder.Marker = b.marked
	if b.hasStart {
		folder.StartedAt = b.started.At
	}

	if b.hasEnd {
		folder.ExitCode, folder.FinishedAt = b.finished.Code, b.finished.At
	}

	return nil
}

// contradiction names a record that contradicts another one, if there is one.
func (b bootRecords) contradiction(instance ManagedInstance) string {
	switch {
	case b.marked && !b.marksBoot(instance):
		return markerRecord
	case b.hasStart && (!b.marked || b.started.marked != b.marker || b.started.At.IsZero()):
		return startedRecord
	case b.hasEnd && !b.endsStart():
		return finishedRecord
	default:
		return ""
	}
}

// marksBoot says whether the marker is one of a boot of this instance.
func (b bootRecords) marksBoot(instance ManagedInstance) bool {
	return b.marker.ManagedInstance == instance && b.marker.Boot != ""
}

// endsStart says whether the exit is one of the boot that started.
func (b bootRecords) endsStart() bool {
	const highest = 255 // The highest exit status.

	code := b.finished.Code
	// An exit status, or the word that there's none. A record without either is damaged.
	said := b.finished.Lost && code == nil ||
		!b.finished.Lost && code != nil && *code >= 0 && *code <= highest

	return b.hasStart && b.finished.marked == b.marker && !b.finished.At.IsZero() && said
}

// readHost adds what the supervisor, the host and the server have said about
// the instance.
func readHost(
	dir string, record intent, recorded bool, boot bootRecords, folder *workloads.Folder,
) error {
	instance := record.ManagedInstance

	err := boot.fill(folder, instance)
	if err == nil {
		err = readClaim(dir, record, recorded, boot.marker, folder)
	}

	if err != nil {
		return err
	}

	return readSaid(dir, instance, folder)
}

// readSaid adds what the host and the server have said about the instance.
func readSaid(dir string, instance ManagedInstance, folder *workloads.Folder) error {
	var causeErr, answerErr error

	folder.Cause, causeErr = readCause(dir, instance)
	folder.Answer, answerErr = readAnswer(dir, instance)

	return errors.Join(causeErr, answerErr)
}

func readAnswer(dir string, instance ManagedInstance) (string, error) {
	var record answered

	found, err := readRecord(dir, answerRecord, &record)
	if err != nil || !found {
		return "", err
	}

	if record.ManagedInstance != instance || record.Answer == "" {
		return "", fmt.Errorf("record %s: %w", filepath.Join(dir, answerRecord), errBadInstance)
	}

	return record.Answer, nil
}

// isHeld reports whether a supervisor or a launch holds the lock of dir.
func isHeld(dir string) (bool, error) {
	lock, held, err := readLock(dir)
	if lock != nil {
		err = errors.Join(lock.Unlock())
	}

	return held, err
}

// readLock takes the lock of dir for a reader, which it shares so that two
// readers never see each other as a supervisor. It's true, without a lock, while
// a supervisor or a launch holds it.
func readLock(dir string) (*files.Lock, bool, error) {
	lock, err := files.TryLock(filepath.Join(dir, ownerLock), files.Shared)

	switch {
	case errors.Is(err, files.ErrLocked):
		return nil, true, nil
	case errors.Is(err, os.ErrNotExist):
		return nil, false, errNoLock
	case err != nil:
		return nil, false, errors.Join(err)
	}

	return lock, false, nil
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

// Clean deletes the files that the supervisor of a dead instance has left. It fails
// while one runs.
func (p Provider) Clean(dir string) error {
	lock, err := files.TryLock(filepath.Join(dir, ownerLock), files.Shared)
	if err != nil {
		return errors.Join(err)
	}

	return errors.Join(discardBoot(dir), lock.Unlock())
}

// Answered records the server's last word about the instance in the folder dir.
func (p Provider) Answered(instance workloads.Folder, answer string) error {
	var (
		record answered
		err    error
	)

	record.ManagedInstance, err = instanceOf(instance)
	if err != nil {
		return err
	}

	record.Answer = answer

	return writeRecord(p.records, instance.Dir, answerRecord, record)
}

// instanceOf reads the instance that the folder of instance is for, and refuses another
// one, such as after a later reservation has taken the folder.
func instanceOf(instance workloads.Folder) (ManagedInstance, error) {
	var record intent

	found, err := readRecord(instance.Dir, instanceRecord, &record)
	if err != nil {
		return record.ManagedInstance, err
	}

	if !found || record.Instance != instance.InstanceID ||
		record.Reservation != instance.Reservation {
		return record.ManagedInstance, fmt.Errorf("folder %s: %w", instance.Dir, errOtherInstance)
	}

	return record.ManagedInstance, nil
}
