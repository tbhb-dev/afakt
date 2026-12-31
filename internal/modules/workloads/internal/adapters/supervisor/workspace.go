// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/sdk/go/workload"
)

var (
	errOwner         = errors.New("the main process's user isn't a number")
	errWorkspaceLink = errors.New("record the workspace through link.sock")
	errNotRecorded   = errors.New("the server didn't record the workspace")
	errNoCommit      = errors.New("the guest cloned a repository and named no commit")
)

// hydrate has the guest clone the repository into the workspace, before the
// first container, and records with the server what it started with. A failure
// of the repository or of a full disk is a [workloads.WorkspaceError]. An empty
// workspace is as the guest boots it, so it needs no call.
func hydrate(
	ctx context.Context, guest *guestclient.Session, instance vmprovider.Boot,
	create guestclient.ContainerCreate,
) error {
	wanted := instance.Receipt.Workspace
	if wanted == nil || wanted.Git == nil {
		return nil
	}

	uid, gid, err := owner(create.User)
	if err != nil {
		return err
	}

	request := guestclient.Hydrate{
		Uid: uid, Gid: gid, Names: create.Names, Git: hydrateGit(*wanted.Git),
	}

	answer, err := guest.HydrateWorkspaceWithResponse(ctx, request)
	if err != nil {
		return workspaceFailure(fmt.Errorf("hydrate the workspace: %w", err))
	}

	status := workloads.WorkspaceStatus{Commit: "", Branch: ""}
	if answer.JSON200 != nil && answer.JSON200.Commit != nil {
		status.Commit = *answer.JSON200.Commit
	}

	if status.Commit == "" {
		return errNoCommit
	}

	if answer.JSON200.Branch != nil {
		status.Branch = *answer.JSON200.Branch
	}

	return recordWorkspace(ctx, instance.ServerSocket, instance.Claim, status)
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

func hydrateGit(git workloads.JobGit) *guestclient.HydrateGit {
	optional := func(text string) *string {
		if text == "" {
			return nil
		}

		return &text
	}

	return &guestclient.HydrateGit{
		Repository: git.Repository, Ref: optional(git.Ref), Branch: optional(git.Branch),
		CreateBranch: &git.CreateBranch,
	}
}

// workspaceFailure gives an error of the guest about the repository or the disk
// the reason that the instance ends with.
func workspaceFailure(err error) error {
	refused, found := errors.AsType[*guestclient.GuestError](err)
	if !found {
		return err
	}

	reason, known := map[string]string{
		"repository_refused": workloads.RepositoryRefusedReason,
		"ref_not_found":      workloads.RefNotFoundReason,
		"branch_not_found":   workloads.BranchNotFoundReason,
		"commit_not_found":   workloads.CommitNotFoundReason,
		"workspace_full":     workloads.WorkspaceFullReason,
	}[refused.Reason]
	if !known {
		return err
	}

	return &workloads.WorkspaceError{Reason: reason, Err: err}
}

// recordWorkspace tells the server what the workspace started with.
func recordWorkspace(
	ctx context.Context, socket string, claim workloads.Claim, status workloads.WorkspaceStatus,
) error {
	const requestLimit = 10 * time.Second

	if !filepath.IsAbs(socket) {
		return errLinkPath
	}

	transport := linkTransport(socket)
	defer transport.CloseIdleConnections()

	client, err := workload.NewClient(
		"http://afakt", workload.WithHTTPClient(socketRequest{transport}),
	)
	if err != nil {
		return fmt.Errorf("make the workspace's client: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, requestLimit)
	defer cancel()

	body := workload.InstanceWorkspace{
		Id: claim.WorkerID, Run: int(claim.Run), Reservation: int(claim.Reservation),
		Commit: status.Commit, Branch: nil,
	}
	if status.Branch != "" {
		body.Branch = &status.Branch
	}

	answer, err := client.RecordInstanceWorkspace(ctx, claim.InstanceID, body)
	if err != nil {
		return errors.Join(errWorkspaceLink, context.Cause(ctx))
	}

	defer func() { _ = answer.Body.Close() }()

	if answer.StatusCode != http.StatusNoContent {
		return fmt.Errorf("%w (HTTP %d)", errNotRecorded, answer.StatusCode)
	}

	return nil
}
