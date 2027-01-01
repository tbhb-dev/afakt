// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"log/slog"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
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

	owner sync.Mutex // Guards run, and the write of its record.
	// run is the highest one of the worker's program that the workload has heard
	// of: at first that of the boot.
	run        int64
	unrecorded error // Why the record of run isn't on the disk.

	ran chan struct{} // Closes once startedAt is set.
	// orphaned closes when the worker of the workload has gone. The exit status of
	// an end after that is none of the command's own, and isn't recorded.
	orphaned  <-chan struct{}
	once      sync.Once
	startedAt time.Time
	endedAt   atomic.Pointer[ending]

	writing sync.Mutex // Guards saved, and the write of the start time.
	saved   bool

	commit  string // The one that the workspace started with, if it did.
	patched bool   // The record of the patch has been made.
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
	r.ran, r.boot, r.run = make(chan struct{}), attempt.marked, attempt.Run

	return r, nil
}

// readAttempt reads the record of the boot of instance, which names that boot.
func readAttempt(dir string, instance ManagedInstance) (attempted, error) {
	var attempt attempted

	found, err := readRecord(dir, attemptRecord, &attempt)
	if err == nil && (!found || attempt.ManagedInstance != instance || attempt.Boot == "") {
		err = errNoAttempt
	}

	return attempt, err
}

// claim returns what names the sender to the server, with the worker's newest
// run, and the receipt from the claim's record.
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
		Run:         r.newestRun(),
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
		Workspace:  received.Workspace,

		StdinContent: received.StdinContent,
	}

	return claim, receipt, nil
}

// accept says whether the workload listens to the worker with this run, and keeps a
// run that's higher than each one before. A nil recorder listens to no worker.
func (r *recorder) accept(worker string, run int64) bool {
	if r == nil {
		return false
	}

	r.owner.Lock()
	defer r.owner.Unlock()

	if worker == "" || worker != r.worker || run < r.run {
		return false
	}

	if run > r.run {
		r.run = run
		// The supervisor's memory decides, so a full disk can't stop a stop. The
		// failure shows when the supervisor ends.
		r.unrecorded = r.writer.Replace(
			filepath.Join(r.dir, runRecord), []byte(strconv.FormatInt(run, 10)),
		)
	}

	return true
}

// runFailure is why the record of the newest run isn't on the disk, or nil.
func (r *recorder) runFailure() error {
	if r == nil {
		return nil
	}

	r.owner.Lock()
	defer r.owner.Unlock()

	return errors.Join(r.unrecorded)
}

func (r *recorder) newestRun() int64 {
	r.owner.Lock()
	defer r.owner.Unlock()

	return r.run
}

// fail stores why the host ends the instance. A reason that's there already
// stays.
func (r *recorder) fail(reason string) error {
	if r == nil {
		return nil
	}

	return writeFirst(r.writer, r.dir, causeRecord, caused{
		ManagedInstance: r.boot.ManagedInstance, Reason: reason, At: r.now().UTC().Round(0),
		Grace: workloads.DefaultTerminationGrace,
	})
}

// refused stores the reason of an instance whose workspace didn't get its files,
// so that it ends with that reason.
func (r *recorder) refused(failure error) error {
	refused, found := errors.AsType[*workloads.WorkspaceError](failure)
	if !found {
		return nil
	}

	return r.fail(refused.Reason)
}

// errInput means that the folder doesn't have the whole input of its instance.
var errInput = errors.New("the input of the instance isn't the one that its receipt names")

// input reads the input that the receipt names from the folder, and checks its
// size and digest, so that no process ever gets a part of it. It's nil without
// one.
func (r *recorder) input(ref *workloads.ContentRef) ([]byte, error) {
	if ref == nil {
		return nil, nil
	}

	data, err := atomicfile.Read(filepath.Join(r.dir, inputFile))
	if err != nil {
		return nil, errors.Join(errInput, err)
	}

	if int64(len(data)) != ref.Size || domain.Digest(data) != ref.Digest {
		return nil, errInput
	}

	return data, nil
}

// ending is when the main process ended, and whether its worker had gone by then.
type ending struct {
	at       time.Time
	orphaned bool
}

// orphanedBy has the recorder keep no exit status that comes after gone has closed.
func (r *recorder) orphanedBy(gone <-chan struct{}) {
	if r != nil {
		r.orphaned = gone
	}
}

// watch has the session tell the recorder what happens to the main process.
func (r *recorder) watch(config *Boot) {
	if r == nil {
		return
	}

	exited := config.Exited
	config.Created, config.Ran, config.Hydrated = r.mark, r.ranNow, r.hydrated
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

	end := ending{at: r.now().UTC().Round(0), orphaned: false}

	select {
	case <-r.orphaned:
		end.orphaned = true // The instance is lost with its worker.
	default:
	}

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

	record.marked, record.At, record.Lost = r.boot, ended.at, ended.orphaned
	if !ended.orphaned {
		record.Code = &status
	}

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
