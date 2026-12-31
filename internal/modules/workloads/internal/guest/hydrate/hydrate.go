// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package hydrate

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"syscall"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// runUser owns the workspace of a main process that runs as root, because a
// command from exec never runs as root.
const runUser = 1000

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// Config is where a workspace is and what fills it.
type Config struct {
	// Workspace is the folder that containers have as /workspace.
	Workspace string
	// Mark is the file that says that the files are complete. It has to be
	// outside Workspace, and no container may reach it.
	Mark string
	// Git is the program, or "" for git on the PATH. In the guest it's the guest's
	// own, and never one of the image.
	Git string
	// Env adds variables to Git's, for a test to trust its own server.
	Env []string
	// Flush writes the files to the disk before the mark says that they're there.
	// Nil leaves that to the system.
	Flush func()
}

// Request is what the workspace gets, and whose it is.
type Request struct {
	// UID and GID are those of the main process.
	UID, GID int
	// Git is the repository to clone. Nil leaves the workspace empty.
	Git *workloads.JobGit
}

// mark is what the file of Config.Mark has.
type mark struct {
	Commit string `json:"commit"`
	Branch string `json:"branch"`
}

// Run puts the files into the workspace and returns what it started with. On a
// disk that has its mark, it changes nothing and returns the same again. Without
// the mark, an earlier try stopped in the middle, so it empties the workspace
// first. An error of the repository or of a full disk is a
// [workloads.GuestError].
func Run(
	ctx context.Context, config Config, request Request,
) (workloads.WorkspaceStatus, error) {
	var none workloads.WorkspaceStatus

	done, found, err := readMark(config.Mark)
	if err != nil || found {
		return done, err
	}

	uid, gid := owner(request.UID, request.GID)

	err = empty(config.Workspace)
	if err == nil {
		err = os.Lchown(config.Workspace, uid, gid)
	}

	if err != nil {
		return none, full(fmt.Errorf("prepare the workspace: %w", err))
	}

	status := none

	if request.Git != nil {
		status, err = clone(ctx, repository{config, id(uid), id(gid)}, *request.Git)
		if err != nil {
			return none, err
		}
	}

	if config.Flush != nil {
		config.Flush()
	}

	err = writeMark(config.Mark, status)
	if err != nil {
		return none, full(err)
	}

	return status, nil
}

// owner is who the workspace of a main process belongs to.
func owner(uid, gid int) (int, int) {
	if uid == 0 {
		return runUser, runUser
	}

	return uid, gid
}

// id is a user or a group of the guest, which the request's schema keeps within
// 31 bits.
func id(number int) uint32 {
	return uint32(max(0, min(number, math.MaxInt32)))
}

// empty removes what's in folder, without following a link.
func empty(folder string) error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		err = os.RemoveAll(filepath.Join(folder, entry.Name()))
		if err != nil {
			return err
		}
	}

	return nil
}

func readMark(path string) (workloads.WorkspaceStatus, bool, error) {
	var (
		status workloads.WorkspaceStatus
		stored mark
	)

	data, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return status, false, nil
	}

	// A mark that can't be read never empties the workspace.
	if err == nil {
		err = json.Unmarshal(data, &stored)
	}

	if err != nil {
		return status, false, fmt.Errorf("read the workspace's mark: %w", err)
	}

	status.Commit, status.Branch = stored.Commit, stored.Branch

	return status, true, nil
}

// writeMark makes a mark that's there whole or not at all, also after the
// machine loses its power. The mark's folder is root's alone.
func writeMark(path string, status workloads.WorkspaceStatus) error {
	part := path + ".part"

	data, err := json.Marshal(mark{Commit: status.Commit, Branch: status.Branch})
	if err == nil {
		err = writeSynced(part, data)
	}

	if err == nil {
		err = os.Rename(part, path)
	}

	if err == nil {
		err = syncPath(filepath.Dir(path))
	}

	if err != nil {
		return fmt.Errorf("mark the workspace as complete: %w", err)
	}

	return nil
}

func writeSynced(path string, data []byte) error {
	const owner = 0o600

	file, err := os.OpenFile(filepath.Clean(path), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, owner)
	if err != nil {
		return err
	}

	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}

	return errors.Join(err, file.Close())
}

func syncPath(path string) error {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return err
	}

	return errors.Join(file.Sync(), file.Close())
}

// full gives an error of a full disk its reason.
func full(err error) error {
	if errors.Is(err, syscall.ENOSPC) {
		return &workloads.GuestError{
			Kind: workloads.GuestResourceExhausted, Reason: WorkspaceFull, Err: err,
		}
	}

	return err
}
