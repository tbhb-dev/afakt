// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// These end the instance of a workload from the server, for its named worker.

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

// stopSlack is how long after the grace period a supervisor that has taken a
// stop may still save the exit, before the worker destroys its machine. After a
// limit, it has the time of a patch as well.
const (
	stopSlack = 5 * time.Second
	// maxCaller is more than a caller takes.
	maxCaller = 1 << 10
	// refusedCall answers a caller that the workload doesn't listen to.
	refusedCall byte = 'R'
)

// caller is what a worker says of itself with a call that changes a workload.
type caller struct {
	Worker string `json:"worker"`
	Run    int64  `json:"run"`
	// Grace is that of a stop, in seconds.
	Grace int64 `json:"grace,omitempty"`
	// Limit says that a stop is for a limit of the instance, which leaves the
	// patch its own time.
	Limit bool `json:"limit,omitempty"`
}

// accept reads who calls on conn, and says whether the workload listens to them. One
// that it doesn't listen to gets refusedCall, and one that it can't read nothing.
func accept(conn net.Conn, records *recorder) (caller, bool) {
	var sender caller

	_ = conn.SetReadDeadline(time.Now().Add(answerLimit))

	err := json.NewDecoder(io.LimitReader(conn, maxCaller)).Decode(&sender)
	if err != nil {
		return sender, false
	}

	accepted := records.accept(sender.Worker, sender.Run)
	if !accepted {
		_, _ = conn.Write([]byte{refusedCall})
	}

	return sender, accepted
}

// Cause stores why the host ends the instance, unless a reason is there already.
func (p Provider) Cause(instance workloads.Folder, cause workloads.Cause) error {
	identity, err := instanceOf(instance)
	if err != nil {
		return err
	}

	record := caused{
		ManagedInstance: identity, Reason: cause.Reason, At: cause.At.UTC().Round(0),
		Grace: cause.Grace,
	}

	return writeFirst(p.records, instance.Dir, causeRecord, record)
}

// writeFirst makes the record name, unless one is there: of two writers at once,
// only the first one's record stays.
func writeFirst(writer atomicfile.Writer, dir, name string, value any) error {
	_, err := os.Lstat(filepath.Join(dir, name))
	if !errors.Is(err, os.ErrNotExist) {
		return errors.Join(err)
	}

	own := name + "." + rand.Text()

	err = writeRecord(writer, dir, own, value)
	if err != nil {
		return err
	}

	err = atomicfile.Place(filepath.Join(dir, own), filepath.Join(dir, name))
	if errors.Is(err, os.ErrExist) {
		return errors.Join(os.Remove(filepath.Join(dir, own)))
	}

	return errors.Join(err, writer.Keep(filepath.Join(dir, name)))
}

func readCause(dir string, instance ManagedInstance) (*workloads.Cause, error) {
	var record caused

	found, err := readRecord(dir, causeRecord, &record)
	if err != nil || !found {
		return nil, err
	}

	if record.ManagedInstance != instance || record.Reason == "" || record.At.IsZero() {
		return nil, fmt.Errorf("record %s of %s: %w", causeRecord, dir, errContradiction)
	}

	return &workloads.Cause{Reason: record.Reason, At: record.At, Grace: record.Grace}, nil
}

// Stop ends the virtual machine of the instance, with grace between TERM and KILL
// for its main process, in the name of the folder's worker with this run. A
// supervisor that doesn't acknowledge the stop within a second, or isn't done a
// moment after the grace period, is ended with its machine. After a limit of the
// instance, it has the time of a patch more. One that answers that it
// refuses the stop, because a later run of the worker has taken it over, is left
// alone. Without a supervisor, there's nothing to do: a launch looks for the stored
// reason before it starts one.
func (p Provider) Stop(
	ctx context.Context, instance workloads.Folder, run int64, grace time.Duration,
) error {
	owner, err := ownerOf(instance)
	if err != nil {
		return err
	}

	held, err := isHeld(instance.Dir)
	if err != nil || !held {
		return err
	}

	handle, err := p.reach(instance)
	if errors.Is(err, os.ErrNotExist) {
		return nil // No boot record, so no supervisor yet.
	}

	if err != nil {
		return err
	}

	watching, unwatch := context.WithCancel(context.WithoutCancel(ctx))
	defer unwatch()

	go watchRelease(watching, instance.Dir, handle.done)

	limit, wait := instance.Cause.Limit(), grace+cmp.Or(p.slack, stopSlack)
	if limit {
		wait += workloads.PatchLimit
	}

	err = handle.askGraceful(ctx, caller{
		Worker: owner.Worker, Run: run,
		Grace: int64(min(max(grace, 0), workloads.MaxTerminationGrace) / time.Second),
		Limit: limit,
	})

	switch {
	case errors.Is(err, errRefused):
		return fmt.Errorf("stop the instance: %w", err)
	case err == nil && handle.exited(wait):
		return nil
	}

	return handle.end(ctx)
}

// reach returns the way to the supervisor of the instance, from the records of its
// folder: the key and the control socket.
func (p Provider) reach(instance workloads.Folder) (*guest, error) {
	record, err := readBoot(instance.Dir)
	if err != nil {
		return nil, err
	}

	handle := new(guest)
	handle.dir, handle.key, handle.done = instance.Dir, record.Key, make(chan struct{})

	if record.Socket != "" {
		handle.socket = p.controlSocket(instance.Dir)
	}

	return handle, nil
}

// watchRelease closes done once no supervisor holds the lock of dir.
func watchRelease(ctx context.Context, dir string, done chan<- struct{}) {
	lock, err := files.WaitLock(ctx, filepath.Join(dir, ownerLock), files.Shared)
	if err == nil {
		_ = lock.Unlock()

		close(done)
	}
}

// askGraceful asks the supervisor for a stop, and returns nil once it has
// acknowledged that. It has a second for it.
func (handle *guest) askGraceful(ctx context.Context, sender caller) error {
	ctx, cancel := context.WithTimeout(ctx, answerLimit)
	defer cancel()

	err := handle.call(ctx, graceOp, sender)
	for errors.Is(err, errUnheard) && ctx.Err() == nil && !handle.exited(retryDelay) {
		err = handle.call(ctx, graceOp, sender)
	}

	return err
}

// call sends opcode with who calls, and waits for the supervisor to take it. It fails
// with errRefused only if the supervisor answers with refusedCall.
func (handle *guest) call(ctx context.Context, opcode byte, sender caller) error {
	data, err := json.Marshal(sender)
	if err != nil {
		return errors.Join(err)
	}

	conn, err := handle.connect(ctx, opcode)
	if err != nil {
		return err
	}

	defer func() { _ = conn.Close() }()

	_ = conn.SetDeadline(time.Now().Add(answerLimit))
	_, err = conn.Write(data)

	var ack [1]byte

	if err == nil {
		_, err = io.ReadFull(conn, ack[:])
	}

	switch {
	case err == nil && ack[0] == refusedCall:
		// The workload has heard of a later run of the worker.
		return fmt.Errorf("%w: %w", errRefused, workloads.ErrRunSuperseded)
	case err == nil && ack[0] != opcode:
		err = os.ErrInvalid
	}

	return errors.Join(err)
}
