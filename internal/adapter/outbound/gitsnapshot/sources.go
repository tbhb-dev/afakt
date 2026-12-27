// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitsnapshot

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	app "go.tbhb.dev/afakt/internal/app/kb"
	"go.tbhb.dev/afakt/internal/domain/kb"
)

var (
	errOutsideRepository = errors.New("path outside the repository")
	errViewKind          = errors.New("unknown kind of view")
)

// Sources reads repositories on this host.
type Sources struct{}

// Root returns the worktree root, including for linked worktrees, or the folder
// that tree names.
func (Sources) Root(ctx context.Context, dir, tree string) (string, error) {
	if tree == "" {
		return worktreeRoot(ctx, dir)
	}

	if !filepath.IsAbs(tree) {
		tree = filepath.Join(dir, tree)
	}

	absolute, err := filepath.Abs(tree)
	if err != nil {
		return "", fmt.Errorf("resolve root %q: %w", tree, err)
	}

	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", fmt.Errorf("resolve root %q: %w", tree, err)
	}

	return resolved, nil
}

// Relative resolves names against a folder, and refuses paths outside the root.
func (Sources) Relative(_ context.Context, paths kb.Paths) ([]string, error) {
	names := make([]string, 0, len(paths.Names))
	for _, name := range paths.Names {
		absolute := name
		if !filepath.IsAbs(name) {
			absolute = filepath.Join(paths.Dir, name)
		}

		absolute, err := filepath.Abs(absolute)
		if err != nil {
			return nil, fmt.Errorf("resolve page %q: %w", name, err)
		}

		if paths.ResolveLinks {
			absolute, err = resolvePage(absolute)
		}

		if err != nil {
			return nil, fmt.Errorf("resolve page %q: %w", name, err)
		}

		relative, err := filepath.Rel(paths.Root, absolute)
		if err != nil || relative == ".." ||
			strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("%w: %q", errOutsideRepository, name)
		}

		names = append(names, filepath.ToSlash(relative))
	}

	return names, nil
}

// Resolve existing ancestors even when the named page was deleted.
func resolvePage(name string) (string, error) {
	resolved, err := filepath.EvalSymlinks(name)
	if !errors.Is(err, os.ErrNotExist) || filepath.Dir(name) == name {
		return resolved, errors.Join(err)
	}

	parent, err := resolvePage(filepath.Dir(name))
	if err != nil {
		return "", err
	}

	return filepath.Join(parent, filepath.Base(name)), nil
}

// Open lists the files of a view.
//
//nolint:ireturn // The use case declares the view that it reads.
func (Sources) Open(ctx context.Context, spec kb.ViewSpec) (app.View, error) {
	snapshot, err := openSnapshot(ctx, spec)
	if err != nil || snapshot == nil {
		return nil, err
	}

	return snapshot, nil
}

func openSnapshot(ctx context.Context, spec kb.ViewSpec) (*Snapshot, error) {
	switch spec.Kind {
	case kb.DirectoryView:
		return openDir(ctx, spec.Root)
	case kb.WorktreeView:
		return openWorktree(ctx, spec.Root)
	case kb.CommitView:
		return openCommit(ctx, spec.Root, spec.Commit)
	default:
		return nil, fmt.Errorf("%w: %d", errViewKind, spec.Kind)
	}
}

// ResolveCommit returns the full object ID of a commit.
func (Sources) ResolveCommit(ctx context.Context, root, rev string) (string, error) {
	return resolveCommit(ctx, root, rev)
}

// MergeBase returns the common ancestor of HEAD and rev.
func (Sources) MergeBase(ctx context.Context, root, rev string) (string, error) {
	return mergeBase(ctx, root, rev)
}

// HasFolder reports whether a folder is on disk now, also through a symbolic link.
func (Sources) HasFolder(_ context.Context, root, name string) bool {
	info, err := os.Stat(filepath.Join(root, name))

	return err == nil && info != nil && info.IsDir()
}

// Recent lists the files and folders at and below a folder that were modified
// after since. Files can disappear during the walk, so it skips what it can't read.
func (Sources) Recent(
	_ context.Context, root, folder string, since time.Time,
) (kb.Changes, error) {
	tree := os.DirFS(root)
	recent := make(map[string]bool)

	err := fs.WalkDir(tree, folder, func(name string, _ fs.DirEntry, _ error) error {
		info, err := fs.Lstat(tree, name)
		if err == nil && info.ModTime().After(since) {
			recent[name] = true
		}

		return nil
	})

	return kb.Changes{Recent: recent}, errors.Join(err)
}

// Exists reports whether a file or folder is on disk now. A symbolic link counts
// even if its target is gone.
func (Sources) Exists(_ context.Context, root, name string) bool {
	_, err := fs.Lstat(os.DirFS(root), name)

	return err == nil
}
