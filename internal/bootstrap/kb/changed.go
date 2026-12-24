// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"path/filepath"
	"strings"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitsnapshot"
)

// Changed returns the root of the checkout that has file, and whether a page
// named relative to that root is file. The root is empty if file isn't under
// docs/src in a checkout.
func Changed(ctx context.Context, file string) (string, func(page string) bool) {
	if file == "" {
		return "", nil
	}

	// An agent can edit a page in another worktree than the one it runs in.
	dir := filepath.Dir(file)

	root, err := gitsnapshot.Root(ctx, dir)
	if err != nil {
		return "", nil
	}

	names, err := relativePages(root, dir, []string{filepath.Base(file)})
	if err != nil || !strings.HasPrefix(names[0], "docs/src/") {
		return "", nil
	}

	return root, func(page string) bool { return page == names[0] }
}
