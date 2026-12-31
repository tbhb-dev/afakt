// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/sdk/go/workload"
)

var (
	errOwner       = errors.New("the main process's user isn't a number")
	errNotRecorded = errors.New("the server didn't record the workspace")
	errNoCommit    = errors.New("the guest cloned a repository and named no commit")
)

// hydrate has the proxy have the guest clone the repository into the workspace,
// before the first container, and records with the server what it started with.
// A failure of the repository or of a full disk is a
// [workloads.WorkspaceError]. An empty workspace is as the guest boots it, so it
// needs no order.
func hydrate(
	ctx context.Context, proxy *orders, instance vmprovider.Boot, create workloads.GuestContainer,
) error {
	wanted := instance.Receipt.Workspace
	if wanted == nil || wanted.Git == nil {
		return nil
	}

	uid, gid, err := owner(create.User)
	if err != nil {
		return err
	}

	status, err := proxy.hydrate(ctx, workloads.GuestHydration{
		UID: uid, GID: gid, Names: create.Names, Git: wanted.Git,
	})
	if err != nil {
		return workspaceFailure(fmt.Errorf("hydrate the workspace: %w", err))
	}

	if status.Commit == "" {
		return errNoCommit
	}

	return recordWorkspace(ctx, instance.Access, instance.InstanceID, status)
}

// owner reads the user and the group of the main process, as USER or
// USER:GROUP. The host gives both as numbers.
func owner(account string) (int, int, error) {
	user, group, found := strings.Cut(account, ":")
	if !found {
		group = user
	}

	uid, userErr := strconv.ParseUint(user, 10, 31)

	gid, groupErr := strconv.ParseUint(group, 10, 31)
	if userErr != nil || groupErr != nil {
		return 0, 0, errOwner
	}

	return int(uid), int(gid), nil
}

// workspaceFailure gives a refusal about the repository or the disk the reason
// that the instance ends with.
func workspaceFailure(err error) error {
	refused, found := errors.AsType[*control.GuestError](err)
	if !found {
		return err
	}

	reason, known := map[string]string{
		"repository_refused": workloads.RepositoryRefusedReason,
		"ref_not_found":      workloads.RefNotFoundReason,
		"branch_not_found":   workloads.BranchNotFoundReason,
		"commit_not_found":   workloads.CommitNotFoundReason,
		"workspace_full":     workloads.WorkspaceFullReason,
	}[refused.Data.Reason]
	if !known {
		return err
	}

	return &workloads.WorkspaceError{Reason: reason, Err: err}
}

// recordWorkspace tells the server what the workspace started with.
func recordWorkspace(
	ctx context.Context, access handover.Access, instanceID string, status workloads.WorkspaceStatus,
) error {
	const requestLimit = 10 * time.Second

	client, err := workloadapi.New(access)
	if err != nil {
		return fmt.Errorf("record the workspace: %w", err)
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(ctx, requestLimit)
	defer cancel()

	body := workload.InstanceWorkspace{Commit: status.Commit, Branch: nil}
	if status.Branch != "" {
		body.Branch = &status.Branch
	}

	answer, err := client.RecordWorkspace(ctx, instanceID, body)
	if err != nil {
		return fmt.Errorf("record the workspace: %w", err)
	}

	defer func() { _ = answer.Body.Close() }()

	if answer.StatusCode != http.StatusNoContent {
		return fmt.Errorf("%w (HTTP %d)", errNotRecorded, answer.StatusCode)
	}

	return nil
}
