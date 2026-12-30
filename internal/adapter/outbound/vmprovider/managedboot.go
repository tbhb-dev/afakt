// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// This is the one way to the boot of a start from the server, for a new claim
// and for one that a worker finds after it has started again.

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
)

// errNotDue means that the start mustn't boot now.
var errNotDue = errors.New("the start isn't due to boot")

// due is what a start that's due to boot has on the disk.
type due struct {
	intent intent
	claim  claimed
}

// bootOnce boots the start with launch, unless it isn't due. It holds the
// folder's lock from the checks on, and launch takes that over. Before launch,
// it stores the attempt, so that the start never boots again. A boot that fails
// before the marker ends the start as failed, unless ctx has ended: then the
// worker stops, and the start ends without another boot.
func (p Provider) bootOnce(
	ctx context.Context, start worker.Folder, room func(context.Context) bool,
	launch func(context.Context, *files.Lock, due) error,
) error {
	lock, taken, err := takeFolder(start.Dir)
	if !taken {
		return err
	}

	passed := false

	defer func() {
		if !passed {
			_ = lock.Unlock()
		}
	}()

	ready, err := p.check(ctx, start, room)
	if errors.Is(err, errNotDue) {
		return nil
	}

	if err != nil {
		return err
	}

	err = writeRecord(p.records, start.Dir, attemptRecord,
		marked{ManagedStart: ready.intent.ManagedStart, Boot: rand.Text()})
	if err != nil {
		return err
	}

	passed = true

	err = launch(ctx, lock, ready)
	if err == nil || ctx.Err() != nil {
		return err
	}

	return errors.Join(err, p.bootFailed(start, err))
}

// takeFolder locks the folder dir for a boot, and says whether it did. One that
// somebody else holds is no error.
func takeFolder(dir string) (*files.Lock, bool, error) {
	lock, err := lockPastReaders(filepath.Join(dir, ownerLock))

	switch {
	case errors.Is(err, files.ErrLocked):
		return nil, false, nil
	case err != nil:
		return nil, false, errors.Join(err)
	}

	return lock, true, nil
}

// bootFailed stores why a boot failed, unless a command may have run.
func (p Provider) bootFailed(start worker.Folder, failure error) error {
	marker, err := readRecord(start.Dir, markerRecord, new(marked))
	if err != nil || marker {
		return err
	}

	reason := worker.BootFailedReason
	if errors.Is(failure, workload.ErrImage) {
		reason = worker.ImageReason
	}

	return p.Cause(start, worker.Cause{
		Reason: reason, At: time.Now(), Grace: worker.DefaultTerminationGrace,
	})
}

// check looks at everything that can forbid a boot: the receipt, the marker, a
// stored attempt, a stop, the deadline and the room. It fails with errNotDue if
// one does, and stores the reason of a limit that's over.
func (p Provider) check(
	ctx context.Context, start worker.Folder, room func(context.Context) bool,
) (due, error) {
	ready, err := readDue(start)
	if err != nil {
		return ready, err
	}

	err = p.inTime(start, ready.claim)
	if err != nil {
		return ready, err
	}

	if !room(ctx) || p.machineElsewhere(ctx, start.Dir) {
		return ready, errNotDue
	}

	return ready, nil
}

// readDue reads the records of a start that may boot: one with its intent and a
// receipt without a stop, and nothing of a boot or of an end.
func readDue(start worker.Folder) (due, error) {
	var ready due

	identity, err := startOf(start)
	if err != nil {
		return ready, err
	}

	_, err = readRecord(start.Dir, startRecord, &ready.intent)
	if err != nil {
		return ready, err
	}

	received, err := readRecord(start.Dir, claimRecord, &ready.claim)
	if err != nil {
		return ready, err
	}

	if !received || ready.claim.ManagedStart != identity || ready.claim.Ended != "" ||
		ready.claim.Stopped {
		return ready, errNotDue
	}

	return ready, unbooted(start.Dir)
}

// unbooted fails with errNotDue if the folder has anything of a boot or a reason
// to end. A record that's damaged counts, too.
func unbooted(dir string) error {
	for _, name := range []string{attemptRecord, markerRecord, causeRecord} {
		_, err := os.Lstat(filepath.Join(dir, name))
		if err == nil {
			return errNotDue
		}

		if !errors.Is(err, os.ErrNotExist) {
			return errors.Join(err)
		}
	}

	return nil
}

// inTime stores why a start whose deadline or time to live is over ends, and
// fails with errNotDue for it.
func (p Provider) inTime(start worker.Folder, claim claimed) error {
	now := time.Now()
	reason := worker.Expired(now, claim.Deadline, claim.ExpiresAt)

	if reason == "" {
		return nil
	}

	err := p.Cause(start, worker.Cause{
		Reason: reason, At: now, Grace: worker.DefaultTerminationGrace,
	})
	if err != nil {
		return fmt.Errorf("record why the start ends: %w", err)
	}

	return errNotDue
}

// machineElsewhere says whether another start's virtual machine may exist. A
// folder that's no evidence may hide one.
func (p Provider) machineElsewhere(ctx context.Context, own string) bool {
	found := p.Starts(ctx)
	for _, other := range found.Starts {
		if other.Dir != own && !other.Gone {
			return true
		}
	}

	return len(found.Unread) > 0
}
