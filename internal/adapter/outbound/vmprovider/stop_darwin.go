// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"encoding/json"
	"errors"
	"os"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

const (
	fenceRecord = "fence" // The managed guest's current owner.
	savedResult = 's'
)

// Discard destroys the live supervisor of the spec's workload, and boots none.
func (p Provider) Discard(ctx context.Context, spec workload.WorkloadSpec) error {
	workloadID, err := workloadIDFor(spec)
	if err != nil {
		return err
	}

	live, err := liveSupervisor(p.dir(workloadID))
	if !live {
		// ErrStopped reports a dead supervisor that left its disk behind.
		if errors.Is(err, workload.ErrStopped) {
			return nil
		}

		return err
	}

	// Launch adopts the live supervisor under the new owner.
	handle, err := p.Launch(ctx, spec)
	if err != nil {
		return err
	}

	return errors.Join(handle.Kill(ctx))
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
