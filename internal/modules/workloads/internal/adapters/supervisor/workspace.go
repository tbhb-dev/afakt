// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
	"go.tbhb.dev/afakt/sdk/go/workload"
)

var (
	errOwner         = errors.New("the main process's user isn't a number")
	errLinkPath      = errors.New("the claimed instance needs an absolute path to link.sock")
	errWorkspaceLink = errors.New("record the workspace through link.sock")
	errNotRecorded   = errors.New("the server didn't record the workspace")
	errNoCommit      = errors.New("the guest cloned a repository and named no commit")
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

//nolint:forbidigo // One Unix socket request with explicit lifecycle limits.
func linkTransport(socket string) *http.Transport {
	transport := new(http.Transport)
	transport.Protocols = new(http.Protocols)
	transport.Protocols.SetUnencryptedHTTP2(true)
	transport.DisableKeepAlives = true
	transport.DisableCompression = true

	transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		conn, err := sockets.Dial(ctx, socket)
		if err != nil {
			return nil, fmt.Errorf("connect to link.sock: %w", err)
		}

		err = sockets.CheckPeer(conn)
		if err != nil {
			_ = conn.Close()

			return nil, err
		}

		return conn, nil
	}

	return transport
}

// socketRequest uses the generated client's request without following redirects
// or buffering another copy of the answer.
type socketRequest struct{ http.RoundTripper }

func (r socketRequest) Do(request *http.Request) (*http.Response, error) {
	answer, err := r.RoundTrip(request)
	if err != nil {
		return nil, fmt.Errorf("send the request on link.sock: %w", err)
	}

	return answer, nil
}
