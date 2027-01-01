// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// A worker that has started again takes over the supervisors that run: it finds each
// one by the records of its folder and presents its run. From then on, a supervisor
// refuses a call with a lower run, so an earlier run of the worker can't stop or
// change the workload.

import (
	"context"
	"net"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// adoptOp presents a worker's run. A [caller] follows it, and the supervisor
// answers with the same byte if it listens to that worker from now on.
const adoptOp byte = 'A'

// takeAdoption answers a worker that takes the workload over.
func takeAdoption(conn net.Conn, records *recorder) {
	_, accepted := accept(conn, records)
	if accepted {
		_, _ = conn.Write([]byte{adoptOp})
	}
}

// Adopt tells the supervisor of the instance that the folder's worker takes it over
// with this run. It needs no server, and fails for an instance without a supervisor
// that listens.
func (p Provider) Adopt(ctx context.Context, instance workloads.Folder, run int64) error {
	owner, err := ownerOf(instance)
	if err != nil {
		return err
	}

	handle, err := p.reach(instance)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, answerLimit)
	defer cancel()

	return handle.call(ctx, adoptOp, caller{
		Worker: owner.Worker, Run: run, Grace: 0, Limit: false,
	})
}
