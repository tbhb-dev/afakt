// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	answerLimit   = time.Second            // A supervisor accepts a stop within this.
	termLimit     = 500 * time.Millisecond // Then SIGTERM gets this long.
	processRecord = "process"              // The supervisor's ID and start time.
	fenceRecord   = "fence"                // The managed guest's current owner.
	savedResult   = 's'
)

var (
	errRefused = errors.New("supervisor refused the request")
	// errUnheard is silence: a dial failed.
	errUnheard = fmt.Errorf("supervisor isn't listening: %w", os.ErrDeadlineExceeded)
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
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
		err := handle.signal(sig)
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
func (handle *guest) signal(sig syscall.Signal) error {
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
		_ = handle.child.Signal(sig) // It fails only once the child has ended.

		return nil
	}

	var pid int

	data, _ = os.ReadFile(filepath.Join(handle.dir, processRecord))
	_, _ = fmt.Sscan(string(data), &pid) // A bad record leaves no usable ID.

	current, err := processIdentity(pid)
	if err != nil || pid <= 1 || current != string(data) {
		return workload.ErrStopped
	}

	_ = syscall.Kill(pid, sig)

	return nil
}

// processIdentity tells a process apart from a later one with the same ID.
func processIdentity(pid int) (string, error) {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return "", errors.Join(err)
	}

	start := info.Proc.P_starttime

	return fmt.Sprintf("%d %d.%06d", pid, start.Sec, start.Usec), nil
}

func recordProcess(dir string, pid int) error {
	record, err := processIdentity(pid)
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
		if err != nil && ctx.Err() != nil { // A discard ends an adopted guest too.
			_ = handle.Kill(context.WithoutCancel(ctx))
		}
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
