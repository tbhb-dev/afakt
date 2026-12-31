// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
)

// recorder writes the host's records of one boot of an instance from the server. Its
// supervisor has one. Nothing that the guest says goes into them but the exit
// code. A nil recorder writes nothing.
type recorder struct {
	dir    string
	writer atomicfile.Writer // Fails only in tests.
	boot   marked
	worker string
	now    func() time.Time

	ran       chan struct{} // Closes once startedAt is set.
	once      sync.Once
	startedAt time.Time
	endedAt   atomic.Pointer[time.Time]

	writing sync.Mutex // Guards saved, and the write of the start time.
	saved   bool
}

// openRecords gives plan the recorder of this boot in the folder dir, if the
// workload is from the server.
func openRecords(plan *boot, dir string) error {
	if !plan.Managed {
		return nil
	}

	var err error

	plan.records, err = openRecorder(dir)

	return err
}

// openRecorder returns the recorder of a boot of the instance in the folder dir.
// Nothing boots without an instance to record.
func openRecorder(dir string) (*recorder, error) {
	var record intent

	found, err := readRecord(dir, instanceRecord, &record)
	instance := record.ManagedInstance

	if err == nil && !found {
		err = errNoInstance
	}

	if err == nil && !record.valid() {
		err = errBadInstance
	}

	if err != nil {
		return nil, err
	}

	attempt, err := readAttempt(dir, instance)
	if err != nil {
		return nil, err
	}

	r := new(recorder)
	r.dir, r.worker, r.now = dir, record.Worker, time.Now
	r.ran, r.boot = make(chan struct{}), attempt

	return r, nil
}

// readAttempt reads the record of the boot of instance, which names that boot.
func readAttempt(dir string, instance ManagedInstance) (marked, error) {
	var attempt marked

	found, err := readRecord(dir, attemptRecord, &attempt)
	if err == nil && (!found || attempt.ManagedInstance != instance || attempt.Boot == "") {
		err = errNoAttempt
	}

	return attempt, err
}

// claim reads the worker's authority and the receipt from the same start record.
func (r *recorder) claim() (workloads.Claim, workloads.Receipt, error) {
	var (
		claim   workloads.Claim
		receipt workloads.Receipt
	)
	if r == nil {
		return claim, receipt, errNoInstance
	}

	var received claimed

	found, err := readRecord(r.dir, claimRecord, &received)
	if err != nil {
		return claim, receipt, err
	}

	if !found || received.ManagedInstance != r.boot.ManagedInstance || received.Ended != "" {
		return claim, receipt, errNotDue
	}

	claim = workloads.Claim{
		InstanceID:  r.boot.Instance,
		WorkerID:    r.worker,
		Run:         received.Run,
		Reservation: r.boot.Reservation,
	}
	receipt = workloads.Receipt{
		Control:    received.Control,
		Run:        received.Run,
		ClaimedAt:  received.ClaimedAt,
		Deadline:   received.Deadline,
		ExpiresAt:  received.ExpiresAt,
		Stopped:    received.Stopped,
		Command:    received.Command,
		LLMProfile: received.LLMProfile,
	}

	return claim, receipt, nil
}

// watch has the session tell the recorder what happens to the main process.
func (r *recorder) watch(config *Boot) {
	if r == nil {
		return
	}

	exited := config.Exited
	config.Created, config.Ran = r.mark, r.ranNow
	config.Exited = func(code int) {
		r.exitedNow()
		exited(code)
	}
}

// mark writes the marker: from here on, a command may have run.
func (r *recorder) mark() error {
	return writeRecord(r.writer, r.dir, markerRecord, r.boot)
}

// ranNow takes the start time, at the first sign that the main process started.
// It never waits.
func (r *recorder) ranNow() {
	r.once.Do(func() {
		r.startedAt = r.now().UTC().Round(0)
		close(r.ran)
	})
}

// exitedNow takes the end time. It never waits.
func (r *recorder) exitedNow() {
	r.ranNow()

	end := r.now().UTC().Round(0)
	r.endedAt.CompareAndSwap(nil, &end)
}

// saveStart writes the start time, if there's one that isn't on the disk yet.
func (r *recorder) saveStart() error {
	select {
	case <-r.ran:
	default:
		return nil
	}

	r.writing.Lock()
	defer r.writing.Unlock()

	if r.saved {
		return nil
	}

	var record startTime

	record.marked, record.At = r.boot, r.startedAt

	err := writeRecord(r.writer, r.dir, startedRecord, record)
	r.saved = err == nil

	return err
}

// recordExit writes how the main process ended. The start time goes first, so
// that no end is on the disk without it.
func (r *recorder) recordExit(status int) error {
	err := r.saveStart()

	ended := r.endedAt.Load()
	if err != nil || ended == nil {
		return errors.Join(err)
	}

	var record exitRecord

	record.marked, record.At, record.Code = r.boot, *ended, &status

	return writeRecord(r.writer, r.dir, finishedRecord, record)
}

// keepStart writes the start time as soon as there is one. If that fails, such as
// on a full disk, it tries again until over closes, with one last try then, whose
// error it returns. over closes when no start can come anymore.
func (r *recorder) keepStart(over <-chan struct{}) error {
	select {
	case <-r.ran:
	case <-over:
	}

	return keepTrying(over, r.saveStart, make(chan struct{}), func(err error) {
		slog.Error("start time not recorded yet", "folder", r.dir, "reason", err)
	})
}

// watchLimits ends a main process that still runs once a limit of its receipt
// passes, so that a worker that never comes back leaves no workload running. It
// looks at the host's clock, which goes on while the computer sleeps.
func (r *recorder) watchLimits(
	receipt workloads.Receipt, ended <-chan struct{}, stopping *halt,
) {
	for r != nil && !r.overdue(receipt, ended, stopping) {
		select {
		case <-ended:
			return
		case <-stopping.forced.Done():
			return
		case <-time.After(followDelay):
		}
	}
}

// overdue reports whether a limit of the receipt has passed for a main process
// that hasn't ended. It then stores why, so that the outcome names the limit, and
// ends the machine.
func (r *recorder) overdue(
	receipt workloads.Receipt, ended <-chan struct{}, stopping *halt,
) bool {
	select {
	case <-ended:
		return false
	default:
	}

	now := time.Now()

	reason := ""
	if r != nil {
		reason = workloads.Expired(now, receipt.Deadline, receipt.ExpiresAt)
	}

	if reason == "" {
		return false
	}

	err := writeFirst(r.writer, r.dir, causeRecord, caused{
		ManagedInstance: r.boot.ManagedInstance, Reason: reason, At: now.UTC().Round(0),
		Grace: workloads.DefaultTerminationGrace,
	})
	// ast-grep-ignore: fault-handling-002 -- The workload has to end even so.
	if err != nil {
		slog.Error("why the instance ends wasn't recorded", "folder", r.dir, "reason", err)
	}

	stopping.force()
	stopping.stop()

	return true
}
