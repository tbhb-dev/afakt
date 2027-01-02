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
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/bytesize"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

// errNotDue means that the instance mustn't boot now.
var errNotDue = errors.New("the instance isn't due to boot")

// due is what an instance that's due to boot has on the disk.
type due struct {
	intent intent
	claim  claimed
}

// bootOnce boots the instance with launch, unless it isn't due. It holds the
// folder's lock from the checks on, and launch takes that over. Before launch,
// it stores the attempt, with the run of the worker's program that boots, so that
// the instance never boots again. A boot that fails
// before the marker ends the instance as failed, unless ctx has ended: then the
// worker stops, and the instance ends without another boot.
func (p Provider) bootOnce(
	ctx context.Context, instance workloads.Folder, run int64, room func(context.Context) bool,
	launch func(context.Context, workloads.Folder, *files.Lock, due) error,
) error {
	lock, taken, err := takeFolder(instance.Dir)
	if !taken {
		return err
	}

	passed := false

	defer func() {
		if !passed {
			_ = lock.Unlock()
		}
	}()

	ready, err := p.check(ctx, instance, room)
	if errors.Is(err, errNotDue) {
		return nil
	}

	if err != nil {
		return err
	}

	err = writeRecord(p.records, instance.Dir, attemptRecord,
		attempted{ManagedInstance: ready.intent.ManagedInstance, Boot: rand.Text(), Run: run})
	if err != nil {
		return err
	}

	passed = true

	err = launch(ctx, instance, lock, ready)
	if errors.Is(err, errNotDue) {
		return nil // The reason to end is stored.
	}

	if err == nil || ctx.Err() != nil {
		return err
	}

	return errors.Join(err, p.bootFailed(instance, err))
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
func (p Provider) bootFailed(instance workloads.Folder, failure error) error {
	marker, err := readRecord(instance.Dir, markerRecord, new(marked))
	if err != nil || marker {
		return err
	}

	reason := workloads.BootFailedReason
	if errors.Is(failure, workloads.ErrImage) {
		reason = workloads.ImageReason
	}

	return p.Cause(instance, workloads.Cause{
		Reason: reason, At: time.Now(), Grace: workloads.DefaultTerminationGrace,
	})
}

// check looks at everything that can forbid a boot: the receipt, the marker, a
// stored attempt, a stop, the deadline and the room. It fails with errNotDue if
// one does, and stores the reason of a limit that's over.
func (p Provider) check(
	ctx context.Context, instance workloads.Folder, room func(context.Context) bool,
) (due, error) {
	ready, err := readDue(instance)
	if err != nil {
		return ready, err
	}

	err = p.inTime(instance, ready.claim)
	if err != nil {
		return ready, err
	}

	if !room(ctx) || p.machineElsewhere(ctx, instance.Dir) {
		return ready, errNotDue
	}

	return ready, nil
}

// readDue reads the records of an instance that may boot: one with its intent and a
// receipt without a stop, and nothing of a boot or of an end.
func readDue(instance workloads.Folder) (due, error) {
	var ready due

	identity, err := instanceOf(instance)
	if err != nil {
		return ready, err
	}

	_, err = readRecord(instance.Dir, instanceRecord, &ready.intent)
	if err != nil {
		return ready, err
	}

	received, err := readRecord(instance.Dir, claimRecord, &ready.claim)
	if err != nil {
		return ready, err
	}

	if !received || ready.claim.ManagedInstance != identity || ready.claim.Ended != "" ||
		ready.claim.Stopped {
		return ready, errNotDue
	}

	return ready, absent(instance.Dir, attemptRecord, markerRecord, causeRecord)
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

// inTime stores why an instance whose deadline or time to live is over ends, and
// fails with errNotDue for it.
func (p Provider) inTime(instance workloads.Folder, claim claimed) error {
	now := time.Now()
	reason := workloads.Expired(now, claim.Deadline, claim.ExpiresAt)

	if reason == "" {
		return nil
	}

	err := p.Cause(instance, workloads.Cause{
		Reason: reason, At: now, Grace: workloads.DefaultTerminationGrace,
	})
	if err != nil {
		return fmt.Errorf("record why the instance ends: %w", err)
	}

	return errNotDue
}

// machineElsewhere says whether another instance's virtual machine may exist. A
// folder that's no evidence may hide one.
func (p Provider) machineElsewhere(ctx context.Context, own string) bool {
	found := p.Instances(ctx)
	for _, other := range found.Instances {
		if other.Dir != own && !other.Gone {
			return true
		}
	}

	return len(found.Unread) > 0
}

// spec is what an instance boots: the image by exactly its digest, the sizes of the
// stored workload, and the command of the receipt. An empty command runs the
// image's own.
func (d due) spec() (workloads.WorkloadSpec, error) {
	var spec workloads.WorkloadSpec

	memory, err := bytesize.ParseBytes(d.intent.Memory)
	if err != nil {
		return spec, fmt.Errorf("read the memory of the instance: %w", err)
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

// launchInstance starts the supervisor of an instance that's due, and returns once it
// has taken over. The workload goes on while this program is stopped, and a later run
// takes it over.
func (p Provider) launchInstance(
	ctx context.Context, instance workloads.Folder, lock *files.Lock, ready due,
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
	// Only the supervisor may read. The writer's end closes once the document is in.
	defer func() { _, _ = life.Close(), lifeEnd.Close() }()

	p.life = life

	handle := new(guest)
	handle.dir, handle.done = instance.Dir, make(chan struct{})
	handle.logPath, handle.failedLog = p.supervisorLog(instance.Dir), p.failedLog(instance.Dir)
	handle.managed, handle.life = true, lifeEnd
	handle.unit = "afakt-instance-" + ready.intent.Instance

	if p.reissue != nil {
		p.vouch = func(ctx context.Context) (handover.Access, error) {
			return p.access(ctx, instance, ready.claim, p.reissue, launchLog{handle})
		}
	}

	err = p.startLocked(ctx, handle, lock, p.plan(handle, spec, ready.claim.LLMProfile))
	if err != nil {
		return err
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

// lastCheck refuses a supervisor whose instance has a reason to end by now.
func (p Provider) lastCheck(instance workloads.Folder, claim claimed) error {
	err := absent(instance.Dir, markerRecord, causeRecord)
	if err != nil {
		return err
	}

	return p.inTime(instance, claim)
}

// plan is what the supervisor of the guest of handle gets to boot spec.
func (p Provider) plan(handle *guest, spec workloads.WorkloadSpec, profile string) boot {
	dir := handle.dir
	handle.socket = p.controlSocket(dir)
	defaults := workloads.DefaultDiskSizes()
	spec.Resources.Disks = workloads.DiskSizes{
		Workspace: cmp.Or(spec.Resources.Disks.Workspace, defaults.Workspace),
		Home:      cmp.Or(spec.Resources.Disks.Home, defaults.Home),
		Scratch:   cmp.Or(spec.Resources.Disks.Scratch, defaults.Scratch),
	}
	plan := boot{
		Assets: p.Assets, Templates: "", Cache: p.Cache,
		Socket: handle.socket, Link: p.Link, Log: handle.logPath, Spec: spec, Key: nil,
	}
	plan.Managed, plan.Piped = p.Managed, p.life != nil

	if profile != "" {
		plan.Model = &Model{Profile: profile, Socket: p.Link, Log: p.modelLog(dir)}
	}

	return plan
}

// hasRun reports whether the main process has ended by itself, or may have.
func (handle *guest) hasRun() bool {
	return ranToEnd(handle.dir)
}
