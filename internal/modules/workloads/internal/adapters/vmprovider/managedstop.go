// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// These end the instance of a workload from the server, for its named worker.

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

// stopSlack is how long after the grace period a supervisor that has taken a
// stop may still save the exit, before the worker destroys its machine.
const stopSlack = 5 * time.Second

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
// for its main process. A supervisor that doesn't acknowledge the stop within a
// second, or isn't done a moment after the grace period, is ended with its
// machine. Without a supervisor, there's nothing to do: a launch looks for the
// stored reason before it starts one.
func (p Provider) Stop(ctx context.Context, instance workloads.Folder, grace time.Duration) error {
	_, err := instanceOf(instance)
	if err != nil {
		return err
	}

	handle, err := p.supervisor(instance)
	if err != nil || handle == nil {
		return err
	}

	watching, unwatch := context.WithCancel(context.WithoutCancel(ctx))
	defer unwatch()

	go watchRelease(watching, instance.Dir, handle.done)

	accepted, err := handle.askGraceful(ctx, grace)
	// A supervisor that refuses has a newer worker, so it's never signaled.
	if err != nil {
		return err
	}

	if accepted && handle.exited(grace+cmp.Or(p.slack, stopSlack)) {
		return nil
	}

	return handle.end(ctx)
}

// supervisor is the running supervisor of the folder of instance, as the worker
// that asks reaches it, or nil without one.
func (p Provider) supervisor(instance workloads.Folder) (*guest, error) {
	held, err := isHeld(instance.Dir)
	if err != nil || !held {
		return nil, err
	}

	record, err := readBoot(instance.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	handle := new(guest)
	handle.dir, handle.key, handle.done = instance.Dir, record.Key, make(chan struct{})
	handle.worker = instance.Worker

	if record.Socket != "" {
		handle.socket = p.controlSocket(instance.Dir)
	}

	return handle, nil
}

// Adopt tells the supervisor of an instance, if one runs, that this run of its
// worker is there now. From then on, it refuses the calls of older runs.
func (p Provider) Adopt(ctx context.Context, instance workloads.Folder) error {
	_, err := instanceOf(instance)
	if err != nil {
		return err
	}

	handle, err := p.supervisor(instance)
	if err != nil || handle == nil {
		return err
	}

	conn, err := handle.ask(ctx, adoptOp, answerLimit)
	if err != nil {
		return fmt.Errorf("adopt the supervisor: %w", err)
	}

	return errors.Join(conn.Close())
}

// watchRelease closes done once no supervisor holds the lock of dir.
func watchRelease(ctx context.Context, dir string, done chan<- struct{}) {
	lock, err := files.WaitLock(ctx, filepath.Join(dir, ownerLock), files.Shared)
	if err == nil {
		_ = lock.Unlock()

		close(done)
	}
}

// askGraceful asks the supervisor for a stop with grace, and reports whether it
// acknowledged that within a second. It fails if the supervisor closes the
// connection instead, which refuses the stop.
func (g *guest) askGraceful(ctx context.Context, grace time.Duration) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, answerLimit)
	defer cancel()

	conn, err := g.connect(ctx, graceOp)
	for errors.Is(err, errUnheard) && ctx.Err() == nil && !g.exited(retryDelay) {
		conn, err = g.connect(ctx, graceOp)
	}

	if err != nil || conn == nil {
		return false, nil //nolint:nilerr // Silence, so the caller ends the supervisor.
	}

	defer func() { _ = conn.Close() }()

	_ = conn.SetDeadline(time.Now().Add(answerLimit))

	seconds := min(max(grace, 0), workloads.MaxTerminationGrace) / time.Second
	_, err = conn.Write([]byte{byte(seconds)})

	var ack [1]byte

	if err == nil {
		_, err = io.ReadFull(conn, ack[:])
	}

	switch {
	case errors.Is(err, os.ErrDeadlineExceeded):
		return false, nil
	case err != nil || ack[0] != graceOp:
		return false, errRefused
	}

	return true, nil
}
