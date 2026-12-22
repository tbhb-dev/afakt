// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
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

var errRefused = errors.New("supervisor refused the request")

// stop ends the guest. A shutdown that the guest didn't confirm returns
// [workload.ErrUnsaved] and keeps a managed guest's disks.
func (handle *guest) stop(ctx context.Context, operation byte) error {
	select {
	case <-handle.done:
		return nil
	default:
	}

	handle.stopping.Store(true)

	saved, err := handle.ask(ctx, operation)

	err = handle.await(ctx, err)
	if err != nil {
		return err
	}

	if operation == 'S' && !saved {
		return workload.ErrUnsaved
	}

	if handle.owner.Generation != 0 {
		return errors.Join(os.RemoveAll(handle.dir))
	}

	return nil
}

// await waits for the guest to end after ask, and ends the supervisor itself
// when it has to.
func (handle *guest) await(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, errRefused) && handle.owner.Generation != 0:
		// Never signal a supervisor that answered and said no.
		if !handle.exited(answerLimit) {
			handle.stopping.Store(false)

			return workload.ErrStopped
		}
	case ctx.Err() != nil:
		return errors.Join(ctx.Err())
	case err != nil || !handle.exited(stopLimit):
		return handle.end()
	}

	return nil
}

func (handle *guest) exited(limit time.Duration) bool {
	select {
	case <-handle.done:
		return true
	case <-time.After(limit):
		return false
	}
}

// ask sends a stop. The supervisor has one second to accept it. For a shutdown,
// ask also reports whether the guest saved its disks.
func (handle *guest) ask(ctx context.Context, operation byte) (bool, error) {
	limit, cancel := context.WithTimeout(ctx, answerLimit)
	defer cancel()

	conn, err := handle.dialStop(limit, operation)
	if err != nil {
		return false, err
	}

	defer func() { _ = conn.Close() }()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()

	var reply [1]byte

	deadline, _ := limit.Deadline()
	_ = conn.SetDeadline(deadline)

	err = handle.name(conn, operation)
	if err == nil {
		_, err = io.ReadFull(conn, reply[:])
	}

	var timeout net.Error

	switch {
	case errors.As(err, &timeout) && timeout.Timeout():
		return false, context.DeadlineExceeded
	case err != nil || reply[0] != operation:
		return false, errRefused
	case operation != 'S':
		return false, nil
	}

	_ = conn.SetDeadline(time.Now().Add(stopLimit))
	_, err = io.ReadFull(conn, reply[:])

	return err == nil && reply[0] == savedResult, nil
}

// name tells a managed supervisor the operation and who asks for it.
func (handle *guest) name(conn net.Conn, operation byte) error {
	if handle.owner.Generation == 0 {
		return nil
	}

	_, err := conn.Write([]byte{operation})
	if err == nil {
		err = json.NewEncoder(conn).Encode(handle.owner)
	}

	return errors.Join(err)
}

// dialStop retries while a new supervisor hasn't opened its socket yet.
func (handle *guest) dialStop(ctx context.Context, operation byte) (net.Conn, error) {
	if handle.owner.Generation != 0 {
		operation = 'F'
	}

	for {
		conn, err := handle.connect(ctx, operation)
		if err == nil {
			return conn, nil
		}

		select {
		case <-handle.done:
			return nil, err
		case <-ctx.Done():
			return nil, context.DeadlineExceeded
		case <-time.After(retryDelay):
		}
	}
}

// end ends a supervisor that didn't answer, by its process ID. The VM belongs to
// that process, so the guest goes with it.
func (handle *guest) end() error {
	pid, err := handle.supervisorPID()
	if err != nil {
		if handle.exited(termLimit) {
			return nil
		}

		return fmt.Errorf("end the supervisor: %w", err)
	}

	_ = syscall.Kill(pid, syscall.SIGTERM)

	if handle.exited(termLimit) {
		return nil
	}

	err = killSession(pid)
	if err != nil {
		return err
	}

	if !handle.exited(stopLimit) {
		return context.DeadlineExceeded
	}

	return nil
}

// supervisorPID returns the process ID only while it's still the supervisor
// that this guest's boot record names.
func (handle *guest) supervisorPID() (int, error) {
	err := handle.checkBoot()
	if err != nil {
		return 0, err
	}

	data, err := os.ReadFile(filepath.Join(handle.dir, processRecord))
	if err != nil {
		return 0, errors.Join(err)
	}

	var pid int

	_, err = fmt.Fscan(strings.NewReader(string(data)), &pid)
	if err != nil || pid <= 1 {
		return 0, os.ErrInvalid
	}

	current, err := processIdentity(pid)
	if err != nil || current != string(data) {
		return 0, workload.ErrStopped
	}

	return pid, nil
}

// checkBoot requires that the boot record still belongs to this guest, and that
// no newer owner has taken a managed one.
func (handle *guest) checkBoot() error {
	var record boot

	data, err := os.ReadFile(filepath.Join(handle.dir, "spec"))
	if err != nil {
		return errors.Join(err)
	}

	//nolint:musttag // Private supervisor schema uses shared workload types.
	err = json.Unmarshal(data, &record)
	if err != nil || !bytes.Equal(record.Key, handle.key) {
		return workload.ErrStopped
	}

	if handle.owner.Generation == 0 {
		return nil
	}

	owner, err := readFence(filepath.Join(handle.dir, fenceRecord))
	if err != nil || owner != handle.owner {
		return workload.ErrStopped
	}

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

// killSession kills the supervisor and the boot children it started. Each
// supervisor leads its own session.
func killSession(leader int) error {
	processes, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return errors.Join(err)
	}

	for _, process := range processes {
		pid := int(process.Proc.P_pid)

		session, err := unix.Getsid(pid)
		if err == nil && session == leader && pid != leader {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}

	err = syscall.Kill(leader, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}

	return errors.Join(err)
}

func readFence(path string) (workload.Owner, error) {
	var owner workload.Owner

	data, err := os.ReadFile(path) //nolint:gosec // Private workload directory.
	if err == nil {
		err = json.Unmarshal(data, &owner)
	}

	return owner, errors.Join(err)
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
