// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// These are what a named worker does with a start before it boots it: it gets
// the images, stores its intent to claim, and stores the server's answer.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"oras.land/oras-go/v2/errdef"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

// partFolder starts the name of a folder that isn't a workload's yet.
const partFolder = ".new-"

var errOtherReceipt = errors.New("another answer to the same claim has another deadline")

// Prepare gets the images of a start, without a virtual machine, a folder of a
// workload or a claim. progress hears how many bytes of the images are there.
func (p Provider) Prepare(
	ctx context.Context, needs worker.Preparation, progress func(done int64),
) error {
	var plan boot

	plan.Assets, plan.Cache = p.Assets, p.Cache
	plan.Spec.ImageRef = pinned(needs.Image, needs.ImageDigest)

	for _, folder := range []string{p.State, p.Cache} {
		if folder == "" {
			continue
		}

		err := files.MakePrivate(folder)
		if err != nil {
			return errors.Join(err)
		}
	}

	// A worker prepares one start at a time, so a part that's there was left by one
	// that crashed.
	err := removeParts(p.State)
	if err != nil {
		return err
	}

	dir, err := os.MkdirTemp(p.State, partFolder)
	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = os.RemoveAll(dir) }()

	from := p.imageSource()
	from.fetcher.Progress = new(vmimage.Progress)

	watching, unwatch := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		defer close(done)

		for {
			progress(from.fetcher.Progress.Done())

			select {
			case <-watching.Done():
				return
			case <-time.After(followDelay):
			}
		}
	}()

	defer func() { unwatch(); <-done }()

	return plan.prepare(ctx, dir, from, nil)
}

// PreparationReason is the reason of a refusal for a preparation that failed
// with failure.
func PreparationReason(failure error) string {
	switch {
	case errors.Is(failure, errdef.ErrNotFound):
		return worker.ImageNotFound
	case errors.Is(failure, workload.ErrUnsupported):
		return worker.ImageInvalid
	default:
		return worker.PreparationFailed
	}
}

// removeParts removes the folders in state that never became a workload's.
func removeParts(state string) error {
	parts, err := filepath.Glob(filepath.Join(state, partFolder+"*"))

	for _, part := range parts {
		err = errors.Join(err, os.RemoveAll(part))
	}

	return errors.Join(err)
}

// pinned is the image reference with exactly this digest, in place of any that
// it has.
func pinned(reference, digest string) string {
	name, _, _ := strings.Cut(reference, "@")

	return name + "@" + digest
}

// valid says whether the record names one start and its workload.
func (r intent) valid() bool { return r.ManagedStart.valid() && r.Workload != "" }

// intentOf is the record of the intent to claim a start. Each reservation has
// one attempt.
func intentOf(start worker.Intent) intent {
	var record intent

	record.Start, record.Reservation, record.Attempt = start.StartID, start.Reservation, 1
	record.Worker, record.Workload = start.WorkerID, start.WorkloadID
	record.Image, record.ImageDigest = start.Image, start.ImageDigest
	record.VCPUs, record.Memory = start.VCPUs, start.Memory
	record.Workspace, record.Scratch = start.WorkspaceBytes, start.ScratchBytes

	return record
}

// Intend stores the intent to claim a start in the folder of its workload, so
// that it lasts, before the claim goes out. A second call for the same
// reservation changes nothing. A folder with an intent that never got a receipt
// makes way for a later one. Any other folder of the workload stays as it is.
func (p Provider) Intend(start worker.Intent) error {
	record := intentOf(start)
	if !p.Managed || !record.valid() {
		return errBadStart
	}

	dir := p.Folder(start.WorkloadID)

	stored, err := p.makeWay(dir, record.ManagedStart)
	if err != nil || stored {
		return err
	}

	err = files.MakePrivate(p.State)
	if err != nil {
		return errors.Join(err)
	}

	// The folder appears with its lock and its intent, or not at all.
	part, err := os.MkdirTemp(p.State, partFolder)
	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = os.RemoveAll(part) }()

	err = errors.Join(
		atomicfile.Create(filepath.Join(part, ownerLock)),
		writeRecord(p.records, part, startRecord, record),
	)
	if err == nil {
		err = errors.Join(os.Rename(part, dir))
	}

	if err != nil {
		return err
	}

	return errors.Join(files.SyncFolder(p.State))
}

// makeWay reports whether dir has the intent for start already. It removes a
// folder whose start certainly never booted: one without a receipt.
func (p Provider) makeWay(dir string, start ManagedStart) (bool, error) {
	var old intent

	_, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	found, err := readRecord(dir, startRecord, &old)

	switch {
	case err != nil:
		return false, err
	case !found:
		return false, fmt.Errorf("folder %s: %w", dir, errNoStart)
	case old.ManagedStart == start:
		return true, nil
	}

	err = neverBooted(dir)
	if err != nil {
		return false, err
	}

	return false, errors.Join(os.RemoveAll(dir))
}

// neverBooted fails unless the start of the folder dir certainly never booted:
// nothing holds it, it has no receipt, and it has no boot record.
func neverBooted(dir string) error {
	var answer claimed

	received, readErr := readRecord(dir, claimRecord, &answer)

	held, lockErr := isHeld(dir)

	err := errors.Join(readErr, lockErr)
	if err != nil {
		return err
	}

	_, bootErr := os.Lstat(filepath.Join(dir, bootRecord))
	if held || received && answer.Ended == "" || !errors.Is(bootErr, fs.ErrNotExist) {
		return fmt.Errorf("folder %s: %w", dir, errOtherStart)
	}

	return nil
}

// Received stores the answer to the claim of the start, so that it lasts. Only
// a stored receipt allows a boot, and its deadline never moves. A receipt with a
// stop, and a start that has ended, store the reason to end too.
func (p Provider) Received(start worker.Folder, answer worker.ClaimAnswer) error {
	identity, err := startOf(start)
	if err != nil {
		return err
	}

	record, reason := claimedOf(identity, answer)

	err = writeFirst(p.records, start.Dir, claimRecord, record)
	if err != nil {
		return err
	}

	var stored claimed

	_, err = readRecord(start.Dir, claimRecord, &stored)
	if err != nil {
		return err
	}

	if !stored.Deadline.Equal(record.Deadline) || !stored.ExpiresAt.Equal(record.ExpiresAt) {
		return fmt.Errorf("folder %s: %w", start.Dir, errOtherReceipt)
	}

	if reason == "" {
		return nil
	}

	return p.Cause(start, worker.Cause{
		Reason: reason, At: time.Now(), Grace: worker.DefaultTerminationGrace,
	})
}

// claimedOf is the record of an answer to the claim of start, and the reason to
// end the start that the answer has, if it has one.
func claimedOf(start ManagedStart, answer worker.ClaimAnswer) (claimed, string) {
	var record claimed

	record.ManagedStart = start

	if ended := answer.Ended; ended != nil {
		record.Ended, record.Reason = ended.Outcome, ended.Reason

		return record, endedReason(*ended)
	}

	receipt := answer.Receipt
	record.Control, record.Run, record.Stopped = receipt.Control, receipt.Run, receipt.Stopped
	record.ClaimedAt = receipt.ClaimedAt.UTC().Round(0)
	record.Deadline = receipt.Deadline.UTC().Round(0)
	record.ExpiresAt = receipt.ExpiresAt.UTC().Round(0)
	record.Command = answer.Command

	if receipt.Stopped {
		return record, worker.StoppedReason
	}

	return record, ""
}

// endedReason is the reason of the end of a start that the server has ended.
func endedReason(ended worker.Disposition) string {
	switch {
	case ended.Outcome == worker.Stopped:
		return worker.StoppedReason
	case ended.Reason != "":
		return ended.Reason
	default:
		return worker.NotStartedReason
	}
}

// Input puts the whole input of a start into a private file of its folder, so
// that a boot finds it.
func (p Provider) Input(start worker.Folder, data []byte) error {
	_, err := startOf(start)
	if err != nil {
		return err
	}

	return errors.Join(p.records.Record(filepath.Join(start.Dir, inputFile), data))
}

// DropInput deletes the input of a start whose virtual machine is gone.
func (p Provider) DropInput(start worker.Folder) error {
	_, err := startOf(start)
	if err != nil {
		return err
	}

	err = os.Remove(filepath.Join(start.Dir, inputFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return errors.Join(err)
}
