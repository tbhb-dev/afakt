// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitsnapshot"
)

// Changed returns the root of the checkout that has the change, and whether a
// page named relative to that root is part of it. The change is file, which can
// be relative to dir. Without one, it's everything under docs/src in the
// checkout of dir that was modified after since. The root is empty if nothing
// under docs/src in a checkout changed.
func Changed(ctx context.Context, dir, file string, since time.Time) (
	string, func(page string) bool,
) {
	if file == "" {
		return modified(ctx, dir, since)
	}

	if !filepath.IsAbs(file) {
		file = filepath.Join(dir, file)
	}

	// An agent can edit a page in another worktree than the one it runs in.
	dir = filepath.Dir(file)

	root, err := gitsnapshot.Root(ctx, dir)
	if err != nil {
		return "", nil
	}

	names, err := relativePages(root, dir, []string{filepath.Base(file)}, true)
	if err != nil || !strings.HasPrefix(names[0], "docs/src/") {
		return "", nil
	}

	return root, func(page string) bool { return page == names[0] }
}

func modified(ctx context.Context, dir string, since time.Time) (string, func(page string) bool) {
	root, err := gitsnapshot.Root(ctx, dir)
	if err != nil {
		return "", nil
	}

	tree := os.DirFS(root)
	recent := make(map[string]bool)

	// Files can disappear during the walk, so skip what can't be read.
	_ = fs.WalkDir(tree, "docs/src", func(name string, _ fs.DirEntry, _ error) error {
		info, err := fs.Lstat(tree, name)
		if err == nil && info.ModTime().After(since) {
			recent[name] = true
		}

		return nil
	})

	if len(recent) == 0 {
		return "", nil
	}

	return root, func(page string) bool {
		// A removed page leaves its trace in the nearest folder that still exists.
		for name := page; name != "." && fs.ValidPath(name); name = path.Dir(name) {
			_, err := fs.Lstat(tree, name)
			if err == nil || recent[name] {
				return recent[name]
			}
		}

		return false
	}
}
