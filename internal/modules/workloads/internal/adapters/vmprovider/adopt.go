// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// A worker that has started again takes over the supervisors that run: it finds each
// one by the records of its folder and presents its run. From then on, a supervisor
// refuses a call with a lower run, so an earlier run of the worker can't stop or
// change the workload.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	// adoptOp presents a worker's run. A [caller] follows it, and the supervisor
	// answers with the same byte if it listens to that worker from now on.
	adoptOp byte = 'A'
	// maxCaller is more than a caller takes.
	maxCaller = 1 << 10
)

// caller is what a worker says of itself with a call that changes a workload.
type caller struct {
	Worker string `json:"worker"`
	Run    int64  `json:"run"`
	// Grace is that of a stop, in seconds.
	Grace int64 `json:"grace,omitempty"`
}

// adopt says whether the workload listens to the worker with this run, and keeps a
// run that's higher than each one before. A nil recorder listens to no worker.
func (r *recorder) adopt(worker string, run int64) bool {
	if r == nil {
		return false
	}

	r.owner.Lock()
	defer r.owner.Unlock()

	if worker != r.worker || run < r.run {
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

// accept reads who calls on conn, and says whether the workload listens to them.
func accept(conn net.Conn, records *recorder) (caller, bool) {
	var sender caller

	_ = conn.SetReadDeadline(time.Now().Add(answerLimit))

	err := json.NewDecoder(io.LimitReader(conn, maxCaller)).Decode(&sender)

	return sender, err == nil && records.adopt(sender.Worker, sender.Run)
}

// takeAdoption answers a worker that takes the workload over.
func takeAdoption(conn net.Conn, records *recorder) {
	_, accepted := accept(conn, records)
	if accepted {
		_, _ = conn.Write([]byte{adoptOp})
	}
}

// Adopt tells the supervisor of the instance that the worker with this run takes it
// over. It fails for an instance without a supervisor that listens.
func (p Provider) Adopt(
	ctx context.Context, instance workloads.Folder, worker workloads.Claim,
) error {
	handle, err := p.reach(instance)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, answerLimit)
	defer cancel()

	return handle.call(ctx, adoptOp, caller{Worker: worker.WorkerID, Run: worker.Run, Grace: 0})
}

// reach returns the way to the supervisor of the instance, from the records of its
// folder: the key and the control socket.
func (p Provider) reach(instance workloads.Folder) (*guest, error) {
	_, err := instanceOf(instance)
	if err != nil {
		return nil, err
	}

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

// call sends opcode with who calls, and waits for the supervisor to take it. It fails
// with errRefused if the supervisor doesn't, and with another error if it's silent.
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
	case errors.Is(err, os.ErrDeadlineExceeded):
		return fmt.Errorf("the supervisor didn't answer: %w", err)
	case err != nil || ack[0] != opcode:
		return errRefused
	}

	return nil
}
