// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/bytesize"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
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
	ctx context.Context, start workloads.Folder, room func(context.Context) bool,
	launch func(context.Context, workloads.Folder, *files.Lock, due) error,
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

	err = launch(ctx, start, lock, ready)
	if errors.Is(err, errNotDue) {
		return nil // The reason to end is stored.
	}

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
func (p Provider) bootFailed(start workloads.Folder, failure error) error {
	marker, err := readRecord(start.Dir, markerRecord, new(marked))
	if err != nil || marker {
		return err
	}

	reason := workloads.BootFailedReason
	if errors.Is(failure, workloads.ErrImage) {
		reason = workloads.ImageReason
	}

	return p.Cause(start, workloads.Cause{
		Reason: reason, At: time.Now(), Grace: workloads.DefaultTerminationGrace,
	})
}

// check looks at everything that can forbid a boot: the receipt, the marker, a
// stored attempt, a stop, the deadline and the room. It fails with errNotDue if
// one does, and stores the reason of a limit that's over.
func (p Provider) check(
	ctx context.Context, start workloads.Folder, room func(context.Context) bool,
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
func readDue(start workloads.Folder) (due, error) {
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

	return ready, absent(start.Dir, attemptRecord, markerRecord, causeRecord)
}

// absent fails with errNotDue if the folder has one of the records, which are of
// a boot or of a reason to end. A record that's damaged counts, too.
func absent(dir string, records ...string) error {
	for _, name := range records {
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
func (p Provider) inTime(start workloads.Folder, claim claimed) error {
	now := time.Now()
	reason := workloads.Expired(now, claim.Deadline, claim.ExpiresAt)

	if reason == "" {
		return nil
	}

	err := p.Cause(start, workloads.Cause{
		Reason: reason, At: now, Grace: workloads.DefaultTerminationGrace,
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

// spec is what a start boots: the image by exactly its digest, the sizes of the
// stored workload, and the command of the receipt. An empty command runs the
// image's own.
func (d due) spec() (workloads.WorkloadSpec, error) {
	var spec workloads.WorkloadSpec

	memory, err := bytesize.ParseBytes(d.intent.Memory)
	if err != nil {
		return spec, fmt.Errorf("read the memory of the start: %w", err)
	}

	spec.ImageRef = pinned(d.intent.Image, d.intent.ImageDigest)
	spec.Resources.VCPUs, spec.Resources.MemoryBytes = d.intent.VCPUs, memory
	spec.Resources.Disks.Workspace = d.intent.Workspace
	spec.Resources.Disks.Scratch = d.intent.Scratch
	spec.Labels = map[string]string{idLabel: d.intent.Workload}
	spec.Command = d.claim.Command
	spec.ImageCommand = len(d.claim.Command) == 0

	return spec, nil
}

// launchStart starts the supervisor of a start that's due, and returns once it
// has taken over. The pipe to it stays open for as long as this program runs, so
// that the workload ends with its worker.
func (p Provider) launchStart(
	ctx context.Context, start workloads.Folder, lock *files.Lock, ready due,
) error {
	spec, err := ready.spec()
	if err != nil {
		return errors.Join(err, lock.Unlock())
	}

	// The log of the supervisor needs its folder.
	if p.Logs != "" {
		err = files.MakePrivate(p.Logs)
		if err != nil {
			return errors.Join(err, lock.Unlock())
		}
	}

	life, lifeEnd, err := os.Pipe()
	if err != nil {
		return errors.Join(err, lock.Unlock())
	}
	// Only the supervisor may hold this end.
	defer func() { _ = life.Close() }()

	client := Client{Remove: false}
	p.client, p.life = &client, life
	p.lastLook = func() error { return p.lastCheck(start, ready.claim) }

	handle := new(guest)
	handle.dir, handle.done = start.Dir, make(chan struct{})
	handle.logPath, handle.failedLog = p.supervisorLog(start.Dir), p.failedLog(start.Dir)
	handle.managed, handle.life = true, lifeEnd

	err = p.startLocked(ctx, handle, lock, p.plan(handle, spec, ready.claim.LLMProfile))
	if err != nil {
		return errors.Join(err, lifeEnd.Close())
	}

	return handle.ready(ctx, cmp.Or(p.launch, launchLimit)+cloneTime(ready.claim.Workspace))
}

// cloneTime is what a clone of a repository adds to the time of a launch: the
// container is ready only after it.
func cloneTime(workspace *workloads.JobWorkspace) time.Duration {
	if workspace == nil {
		return 0
	}

	return workloads.HydrateLimit
}

// lastCheck refuses a supervisor whose start has a reason to end by now.
func (p Provider) lastCheck(start workloads.Folder, claim claimed) error {
	err := absent(start.Dir, markerRecord, causeRecord)
	if err != nil {
		return err
	}

	return p.inTime(start, claim)
}

// plan is what the supervisor of the guest of handle gets to boot spec.
func (p Provider) plan(handle *guest, spec workloads.WorkloadSpec, profile string) boot {
	dir := handle.dir
	handle.socket = p.controlSocket(dir)
	spec.Resources.Disks = cmp.Or(spec.Resources.Disks, workloads.DefaultDiskSizes())
	plan := boot{
		Assets: p.Assets, Templates: "", Cache: p.Cache,
		Socket: handle.socket, Link: p.Link, Log: handle.logPath, Spec: spec, Key: nil,
	}
	plan.Client, plan.Managed = p.client, p.Managed

	if profile != "" {
		plan.Model = &Model{Profile: profile, Socket: p.Link, Log: p.modelLog(dir)}
	}

	return plan
}

// hasRun reports whether the main process has ended by itself, or may have.
func (handle *guest) hasRun() bool {
	return ranToEnd(handle.dir)
}
