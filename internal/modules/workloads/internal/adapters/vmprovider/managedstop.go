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

// Cause stores why the host ends the instance, unless a reason is there already. A
// later stop with a shorter grace shortens a stop's, and changes nothing else.
func (p Provider) Cause(instance workloads.Folder, cause workloads.Cause) error {
	identity, err := instanceOf(instance)
	if err != nil {
		return err
	}

	record := caused{
		ManagedInstance: identity, Reason: cause.Reason, At: cause.At.UTC().Round(0),
		Signal: cause.Signal, Grace: cause.Grace,
	}

	stored, err := readCause(instance.Dir, identity)
	if err == nil && stored != nil && cause.Reason == workloads.StoppedReason &&
		stored.ShortenedBy(cause.Grace) {
		record.At, record.Signal = stored.At, stored.Signal

		return replaceRecord(p.records, instance.Dir, causeRecord, record)
	}

	// A record that can't be read stays too.
	return writeFirst(p.records, instance.Dir, causeRecord, record)
}

// replaceRecord writes the record name in place of the one that's there. Unlike
// [writeRecord], it never leaves the folder without one.
func replaceRecord(writer atomicfile.Writer, dir, name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return errors.Join(err)
	}

	return errors.Join(writer.Replace(filepath.Join(dir, name), data))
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

	return &workloads.Cause{
		Reason: record.Reason, At: record.At, Signal: record.Signal, Grace: record.Grace,
	}, nil
}

// Stop ends the virtual machine of the instance. Its main process gets signal first,
// TERM without one, and KILL once grace is over. A later call with a shorter
// grace shortens that. A supervisor that doesn't acknowledge the stop within a
// second, or isn't done a moment after the grace period, is ended with its
// machine. Without a supervisor, there's nothing to do: a launch looks for the
// stored reason before it starts one.
func (p Provider) Stop(
	ctx context.Context, instance workloads.Folder, signal workloads.Signal, grace time.Duration,
) error {
	_, err := instanceOf(instance)
	if err != nil {
		return err
	}

	held, err := isHeld(instance.Dir)
	if err != nil || !held {
		return err
	}

	record, err := readBoot(instance.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	handle := new(guest)
	handle.dir, handle.key, handle.done = instance.Dir, record.Key, make(chan struct{})

	if record.Socket != "" {
		handle.socket = p.controlSocket(instance.Dir)
	}

	watching, unwatch := context.WithCancel(context.WithoutCancel(ctx))
	defer unwatch()

	go watchRelease(watching, instance.Dir, handle.done)

	if handle.askGraceful(ctx, signal, grace) && handle.exited(grace+cmp.Or(p.slack, stopSlack)) {
		return nil
	}

	return handle.end(ctx)
}

// watchRelease closes done once no supervisor holds the lock of dir.
func watchRelease(ctx context.Context, dir string, done chan<- struct{}) {
	lock, err := files.WaitLock(ctx, filepath.Join(dir, ownerLock), files.Shared)
	if err == nil {
		_ = lock.Unlock()

		close(done)
	}
}

// askGraceful asks the supervisor for a stop with signal and grace, and reports
// whether it acknowledged that within a second.
func (g *guest) askGraceful(
	ctx context.Context, signal workloads.Signal, grace time.Duration,
) bool {
	ctx, cancel := context.WithTimeout(ctx, answerLimit)
	defer cancel()

	conn, err := g.connect(ctx, graceOp)
	for errors.Is(err, errUnheard) && ctx.Err() == nil && !g.exited(retryDelay) {
		conn, err = g.connect(ctx, graceOp)
	}

	if err != nil || conn == nil {
		return false
	}

	defer func() { _ = conn.Close() }()

	_ = conn.SetDeadline(time.Now().Add(answerLimit))

	seconds := min(max(grace, 0), workloads.MaxTerminationGrace) / time.Second
	_, err = conn.Write([]byte{byte(seconds), signalByte(signal)})

	var ack [1]byte

	if err == nil {
		_, err = io.ReadFull(conn, ack[:])
	}

	return err == nil && ack[0] == graceOp
}
