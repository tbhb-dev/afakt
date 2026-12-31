// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/containerd/continuity/fs"
)

const (
	// inWorkspace is where a container has the workspace. The mount is there,
	// because Git and other tools record the path without links.
	inWorkspace = "/workspace"
	// workspaceLink is beside the workload's other folders, and leads to inWorkspace.
	workspaceLink = "/mnt/workload/workspace"
)

// linkWorkspace puts the link to the workspace into the image's files at root,
// in place of whatever the image has there. A link of the image on the way
// never leads out of root. A folder that the image lacks is as open as its /, so
// that the container's user gets through.
func linkWorkspace(root string) error {
	top, err := os.Stat(root)
	if err != nil {
		return fmt.Errorf("link %s to the workspace: %w", workspaceLink, err)
	}

	parent, err := fs.RootPath(root, filepath.Dir(workspaceLink))
	if err == nil {
		err = os.MkdirAll(parent, top.Mode().Perm())
	}

	link := filepath.Join(parent, filepath.Base(workspaceLink))
	if err == nil {
		err = os.RemoveAll(link)
	}

	if err == nil {
		err = os.Symlink(inWorkspace, link)
	}

	if err != nil {
		return fmt.Errorf("link %s to the workspace: %w", workspaceLink, err)
	}

	return nil
}
