// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/process"
)

const (
	answerLimit = time.Second            // A supervisor accepts a stop within this.
	termLimit   = 500 * time.Millisecond // Then SIGTERM gets this long.
	// An accepted shutdown has this long to report: the save, then power-off.
	resultLimit = supervisor.SaveLimit + stopLimit
	// mainOutputLimit bounds the wait for a run to receive its last output and status.
	mainOutputLimit = 10 * time.Second
	processRecord   = "process" // The supervisor's ID and start time.
	fenceRecord     = "fence"   // The managed guest's current owner.
	savedResult     = 's'
)

// stopAfterExit requests shutdown after a record attempt and after the
// attached output has finished. over also ends the wait on a failed session.
func stopAfterExit(tried, over, output <-chan struct{}, stop func()) {
	select {
	case <-tried:
	case <-over:
		return
	}

	if output != nil {
		select {
		case <-output:
		case <-time.After(mainOutputLimit):
		case <-over:
			return
		}
	}

	stop()
}

var (
	errRefused = errors.New("supervisor refused the request")
	// errUnheard is silence: a dial failed.
	errUnheard    = fmt.Errorf("supervisor isn't listening: %w", os.ErrDeadlineExceeded)
	errEndedFirst = errors.New("the workload ended before anyone deleted it")
)

func (handle *guest) exited(limit time.Duration) bool {
	select {
	case <-handle.done: // Checked first, so a zero limit is exact.
		return true
	default:
	}

	select {
	case <-handle.done:
		return true
	case <-time.After(limit):
		return false
	}
}

// end signals the supervisor. It owns the VM and starts no process, so both go.
func (handle *guest) end() error {
	for _, stop := range []func(*os.Process) error{process.Terminate, (*os.Process).Kill} {
		err := handle.signal(stop)
		if handle.exited(termLimit) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("end the supervisor: %w", err)
		}
	}

	if !handle.exited(stopLimit) {
		return fmt.Errorf("end the supervisor: %w", os.ErrDeadlineExceeded)
	}

	return nil
}

// signal reaches the supervisor only while the records still name this guest's.
func (handle *guest) signal(stop func(*os.Process) error) error {
	var record boot

	data, _ := os.ReadFile(filepath.Join(handle.dir, "spec"))
	//nolint:musttag // Private supervisor schema uses shared workload types.
	err := json.Unmarshal(data, &record) // A missing file fails here too.
	if err != nil || !bytes.Equal(record.Key, handle.key) {
		return workload.ErrStopped
	}

	if handle.owner.Generation != 0 {
		fence, _ := os.ReadFile(filepath.Join(handle.dir, fenceRecord))

		owner, err := json.Marshal(handle.owner) // As writeFence wrote it.
		if err != nil || !bytes.Equal(fence, owner) {
			return workload.ErrStopped
		}
	}

	// The handle names our own child exactly, even after its ID is reused.
	if handle.child != nil {
		_ = stop(handle.child) // It fails only once the child has ended.

		return nil
	}

	return handle.signalRecorded(stop)
}

// signalRecorded reaches a supervisor that another process started.
func (handle *guest) signalRecorded(stop func(*os.Process) error) error {
	var pid int

	data, _ := os.ReadFile(filepath.Join(handle.dir, processRecord))
	_, _ = fmt.Sscan(string(data), &pid) // A bad record leaves no usable ID.

	current, err := process.Identity(pid)
	if err != nil || pid <= 1 || current != string(data) {
		return workload.ErrStopped
	}

	target, err := os.FindProcess(pid)
	if err == nil {
		_ = stop(target)
	}

	return errors.Join(err)
}

func recordProcess(dir string, pid int) error {
	record, err := process.Identity(pid)
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, processRecord), []byte(record), privateFile)
	}

	return errors.Join(err)
}

// Discard destroys the live supervisor of spec.Owner's workload, and boots none.
func (p Provider) Discard(ctx context.Context, spec workload.WorkloadSpec) error {
	handle := new(guest)
	handle.dir = p.Folder(spec.Owner.WorkloadID)
	handle.owner, handle.done = spec.Owner, make(chan struct{})

	live, err := liveSupervisor(handle.dir)
	// ErrStopped reports a dead supervisor that left its disk behind.
	if errors.Is(err, workload.ErrStopped) {
		return nil
	}

	if !live {
		return err
	}

	// Launch would wait for health first. A guest that never gets it must go too.
	err = p.start(ctx, handle, spec)
	if err == nil {
		err = handle.authorize(ctx, 'B')
	}

	if err == nil {
		err = handle.Kill(ctx)
	}

	return errors.Join(err)
}

func writeFence(path string, owner workload.Owner) error {
	data, err := json.Marshal(owner)
	if err == nil {
		err = os.WriteFile(path+".new", data, privateFile)
	}

	if err == nil {
		err = os.Rename(path+".new", path)
	}

	return errors.Join(err)
}
