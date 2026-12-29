// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"crypto/rand"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

// recorder writes the host's records of one boot of a start from the server. Its
// supervisor has one. Nothing that the guest says goes into them but the exit
// code. A nil recorder is one of a local workload, and writes nothing.
type recorder struct {
	dir    string
	writer atomicfile.Writer // Fails only in tests.
	boot   marked
	now    func() time.Time

	ran       chan struct{} // Closes once startedAt is set.
	once      sync.Once
	startedAt time.Time
	endedAt   atomic.Pointer[time.Time]

	writing sync.Mutex // Guards saved, and the write of the start time.
	saved   bool
}

// recorder returns the one of this boot in the folder dir, or nil for a local
// workload. Nothing boots without a start to record.
func (plan boot) recorder(dir string) (*recorder, error) {
	if !plan.Managed {
		return nil, nil //nolint:nilnil // A local workload has no records.
	}

	return openRecorder(dir)
}

// openRecorder returns the recorder of a boot of the start in the folder dir.
func openRecorder(dir string) (*recorder, error) {
	var start ManagedStart

	found, err := readRecord(dir, startRecord, &start)
	if err == nil && !found {
		err = errNoStart
	}

	if err == nil && !start.valid() {
		err = errBadStart
	}

	if err != nil {
		return nil, err
	}

	r := new(recorder)
	r.dir, r.now, r.ran = dir, time.Now, make(chan struct{})
	r.boot.ManagedStart, r.boot.Boot = start, rand.Text()

	return r, nil
}

// watch has the session tell the recorder what happens to the main process.
func (r *recorder) watch(config *supervisor.Config) {
	if r == nil {
		return
	}

	exited := config.Exited
	config.Creating, config.Ran = r.mark, r.ranNow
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

	moment := r.now().UTC().Round(0)
	r.endedAt.CompareAndSwap(nil, &moment)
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

	record.marked, record.Code, record.At = r.boot, status, *ended

	return writeRecord(r.writer, r.dir, finishedRecord, record)
}

// keepStart writes the start time as soon as there is one. If that fails, such as
// on a full disk, it tries again until over closes, with one last try then. over
// closes when no start can come anymore.
func (r *recorder) keepStart(over <-chan struct{}) {
	select {
	case <-r.ran:
	case <-over:
	}

	// ast-grep-ignore: fault-handling-003 -- Retries the start time while running, with one last try at shutdown.
	for logged, last := false, false; ; logged = true {
		err := r.saveStart()
		if err == nil {
			return
		}

		if !logged || last {
			slog.Error("start time not recorded yet", "folder", r.dir, "reason", err)
		}

		if last {
			return
		}

		select {
		case <-over:
			last = true
		case <-time.After(followDelay):
		}
	}
}
