// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package control

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"sync"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

var errWorker = errors.New("the request doesn't name a run of a worker")

// AppendWorker adds to a request the run of the worker that sends it, unless it
// names none. Each request to the supervisor of a workload from the server has it
// after the opcode.
func AppendWorker(request []byte, worker workloads.WorkerRun) []byte {
	if worker.ID == "" || len(worker.ID) > math.MaxUint8 {
		return request
	}

	//nolint:gosec // A run counts from 1, and the length is checked above.
	request = append(binary.BigEndian.AppendUint64(request, uint64(worker.Run)), byte(len(worker.ID)))

	return append(request, worker.ID...)
}

// ReadWorker reads what [AppendWorker] added to a request.
func ReadWorker(from io.Reader) (workloads.WorkerRun, error) {
	var (
		none  workloads.WorkerRun
		fixed [9]byte // The run, and the length of the ID.
	)

	_, err := io.ReadFull(from, fixed[:])
	if err != nil {
		return none, fmt.Errorf("%w: %w", errWorker, err)
	}

	run := binary.BigEndian.Uint64(fixed[:8])
	id := make([]byte, fixed[8])

	_, err = io.ReadFull(from, id)
	if err != nil || len(id) == 0 || run == 0 || run > math.MaxInt64 {
		return none, errors.Join(errWorker, err)
	}

	return workloads.WorkerRun{ID: string(id), Run: int64(run)}, nil
}

// Newest admits the requests of the newest run of one worker that a supervisor has
// seen, so that an older one that still runs can't stop or change the workload.
type Newest struct {
	mu     sync.Mutex
	worker workloads.WorkerRun
	keep   func(run int64) error
}

// NewNewest starts with the run of the worker that boots the workload. keep stores
// each higher run before it's admitted.
func NewNewest(booted workloads.WorkerRun, keep func(run int64) error) *Newest {
	newest := new(Newest)
	newest.worker, newest.keep = booted, keep

	return newest
}

// Admit reports whether asker may have its request served. It refuses another
// worker, a lower run, and a higher run that it can't store.
func (n *Newest) Admit(asker workloads.WorkerRun) bool {
	n.mu.Lock()
	defer n.mu.Unlock()

	if asker.ID != n.worker.ID || asker.Run < n.worker.Run {
		return false
	}

	if asker.Run > n.worker.Run {
		if n.keep(asker.Run) != nil {
			return false
		}

		n.worker.Run = asker.Run
	}

	return true
}
