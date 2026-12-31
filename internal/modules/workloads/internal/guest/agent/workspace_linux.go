// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"context"
	"errors"
	"path/filepath"

	"golang.org/x/sys/unix"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/hydrate"
)

// hydratedMark is the file beside the workspace, on its disk, that says that its
// files are complete. No container has it.
const hydratedMark = "hydrated.json"

// Hydrate puts the files into the workspace. A repository needs the network,
// which this sets up then, so that Git's connections go the way of the
// workload's other traffic.
func (g *guest) Hydrate(
	ctx context.Context, request workloads.GuestHydration,
) (workloads.WorkspaceStatus, error) {
	var none workloads.WorkspaceStatus

	if request.Git != nil {
		err := g.online(request.Names)
		if err != nil {
			return none, err
		}
	}

	status, err := hydrate.Run(ctx, hydrate.Config{
		Workspace: g.Workspace, Mark: filepath.Join(filepath.Dir(g.Workspace), hydratedMark),
		Git: "", Env: nil, Flush: unix.Sync, // The guest's own Git, on the PATH.
	}, hydrate.Request{UID: request.UID, GID: request.GID, Git: request.Git})

	// A failure without a reason of its own is the guest's.
	if _, known := errors.AsType[*workloads.GuestError](err); err != nil && !known {
		return none, failure(workloads.GuestInternal, "hydrate_failed", err)
	}

	return status, err
}
