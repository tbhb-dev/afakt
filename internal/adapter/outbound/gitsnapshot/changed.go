// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitsnapshot

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Changed returns the root of the checkout that has the change, and whether a
// repository-relative path is part of it. The change is file, which can be
// relative to dir. Without file, it finds changes made after since under subtree.
// Subtree is a slash-separated repository-relative directory without a trailing slash.
func Changed(ctx context.Context, dir, file, subtree string, since time.Time) (
	string, func(name string) bool,
) {
	if file == "" {
		return modified(ctx, dir, subtree, since)
	}

	if !filepath.IsAbs(file) {
		file = filepath.Join(dir, file)
	}

	// The edited file can be in a different worktree than dir.
	dir = filepath.Dir(file)

	root, err := Root(ctx, dir)
	if err != nil {
		return "", nil
	}

	names, err := RelativePaths(root, dir, []string{filepath.Base(file)}, true)
	if err != nil || !strings.HasPrefix(names[0], subtree+"/") {
		return "", nil
	}

	return root, func(name string) bool { return name == names[0] }
}

func modified(ctx context.Context, dir, subtree string, since time.Time) (string, func(name string) bool) {
	root, err := Root(ctx, dir)
	if err != nil {
		return "", nil
	}

	tree := os.DirFS(root)
	recent := make(map[string]bool)

	// Files can disappear during the walk, so skip what can't be read.
	_ = fs.WalkDir(tree, subtree, func(name string, _ fs.DirEntry, _ error) error {
		info, err := fs.Lstat(tree, name)
		if err == nil && info.ModTime().After(since) {
			recent[name] = true
		}

		return nil
	})

	if len(recent) == 0 {
		return "", nil
	}

	return root, func(file string) bool {
		// A removed file leaves its trace in the nearest folder that still exists.
		for name := file; name != "." && fs.ValidPath(name); name = path.Dir(name) {
			_, err := fs.Lstat(tree, name)
			if err == nil || recent[name] {
				return recent[name]
			}
		}

		return false
	}
}
