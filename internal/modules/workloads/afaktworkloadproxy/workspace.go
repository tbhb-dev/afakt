// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"context"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Hydrate sets the guest's clock, and has the guest put the files of a repository into the workspace.
func (c *containers) Hydrate(
	ctx context.Context, wanted workloads.GuestHydration,
) (workloads.WorkspaceStatus, error) {
	var none workloads.WorkspaceStatus

	guest, err := c.session(ctx)
	if err != nil {
		return none, err
	}

	// A clone over HTTPS needs the time of day.
	err = setClock(ctx, guest)
	if err != nil {
		return none, err
	}

	answer, err := guest.HydrateWorkspaceWithResponse(ctx, hydration(wanted))
	if err != nil {
		return none, refused(err)
	}

	status := workloads.WorkspaceStatus{Commit: "", Branch: ""}
	if answer.JSON200 != nil && answer.JSON200.Commit != nil {
		status.Commit = *answer.JSON200.Commit
	}

	if answer.JSON200 != nil && answer.JSON200.Branch != nil {
		status.Branch = *answer.JSON200.Branch
	}

	return status, nil
}

func hydration(wanted workloads.GuestHydration) guestclient.Hydrate {
	request := guestclient.Hydrate{
		Uid: wanted.UID, Gid: wanted.GID, Names: given(wanted.Names), Git: nil,
	}
	if wanted.Git != nil {
		request.Git = &guestclient.HydrateGit{
			Repository: wanted.Git.Repository, Ref: named(wanted.Git.Ref),
			Branch: named(wanted.Git.Branch), CreateBranch: &wanted.Git.CreateBranch,
		}
	}

	return request
}
