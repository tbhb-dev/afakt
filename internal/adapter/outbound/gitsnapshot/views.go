// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitsnapshot

import (
	"context"
	"errors"
	"fmt"
)

// OpenCurrent opens the requested directory, index, or worktree view.
// An explicit directory takes precedence over the index.
func OpenCurrent(ctx context.Context, root string, directory, staged bool) (*Snapshot, error) {
	open := OpenWorktree

	if directory {
		open = OpenDir
	} else if staged {
		open = OpenIndex
	}

	snapshot, err := open(ctx, root)
	if err != nil {
		return nil, fmt.Errorf("open current view: %w", err)
	}

	return snapshot, nil
}

// OpenAncestor opens the merge base of HEAD and origin/main.
func OpenAncestor(ctx context.Context, root string) (*Snapshot, error) {
	merge, err := MergeBase(ctx, root, "origin/main")
	if err != nil {
		return nil, fmt.Errorf("resolve ancestor: %w", err)
	}

	ancestor, err := OpenCommit(ctx, root, merge)

	return ancestor, errors.Join(err)
}
