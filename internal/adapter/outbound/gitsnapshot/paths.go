// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitsnapshot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var errOutsideRepository = errors.New("path outside the repository")

// SourceRoot resolves an explicit directory or finds the checkout of dir.
func SourceRoot(ctx context.Context, dir, tree string) (string, error) {
	if tree == "" {
		root, err := Root(ctx, dir)

		return root, errors.Join(err)
	}

	if !filepath.IsAbs(tree) {
		tree = filepath.Join(dir, tree)
	}

	absolute, err := filepath.Abs(tree)
	if err != nil {
		return "", fmt.Errorf("resolve root %q: %w", tree, err)
	}

	root, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", fmt.Errorf("resolve root %q: %w", tree, err)
	}

	return root, nil
}

// RelativePaths preserves the order of paths and makes them relative to root.
// Worktree paths resolve symlinks. Commit paths use only path spelling.
func RelativePaths(root, dir string, paths []string, resolveLinks bool) ([]string, error) {
	names := make([]string, 0, len(paths))
	for _, name := range paths {
		absolute := name
		if !filepath.IsAbs(name) {
			absolute = filepath.Join(dir, name)
		}

		absolute, err := filepath.Abs(absolute)
		if err != nil {
			return nil, fmt.Errorf("resolve page %q: %w", name, err)
		}

		if resolveLinks {
			absolute, err = resolvePath(absolute)
		}

		if err != nil {
			return nil, fmt.Errorf("resolve page %q: %w", name, err)
		}

		relative, err := filepath.Rel(root, absolute)
		if err != nil || relative == ".." ||
			strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("%w: %q", errOutsideRepository, name)
		}

		names = append(names, filepath.ToSlash(relative))
	}

	return names, nil
}

// Resolve existing ancestors even when the named file was deleted.
func resolvePath(name string) (string, error) {
	resolved, err := filepath.EvalSymlinks(name)
	if !errors.Is(err, os.ErrNotExist) || filepath.Dir(name) == name {
		return resolved, errors.Join(err)
	}

	parent, err := resolvePath(filepath.Dir(name))
	if err != nil {
		return "", err
	}

	return filepath.Join(parent, filepath.Base(name)), nil
}
