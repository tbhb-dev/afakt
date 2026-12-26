// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/domain/kb"
)

// Changed returns the root of the checkout that has the change, and whether a
// page named relative to that root is part of it. The change is file, which can
// be relative to dir. Without one, it's everything under docs/src in the
// checkout of dir that was modified after since. The root is empty if nothing
// under docs/src in a checkout changed.
func (r *Reader) Changed(ctx context.Context, dir, file string, since time.Time) (
	string, func(page string) bool,
) {
	if file == "" {
		return r.modified(ctx, dir, since)
	}

	if !filepath.IsAbs(file) {
		file = filepath.Join(dir, file)
	}

	// An agent can edit a page in another worktree than the one it runs in.
	dir = filepath.Dir(file)

	root, err := r.sources.Root(ctx, dir, "")
	if err != nil {
		return "", nil
	}

	names, err := r.sources.Relative(ctx, kb.Paths{
		Root: root, Dir: dir, Names: []string{filepath.Base(file)}, ResolveLinks: true,
	})
	if err != nil || !strings.HasPrefix(names[0], kb.Folder+"/") {
		return "", nil
	}

	return root, func(page string) bool { return page == names[0] }
}

func (r *Reader) modified(
	ctx context.Context, dir string, since time.Time,
) (string, func(page string) bool) {
	root, err := r.sources.Root(ctx, dir, "")
	if err != nil {
		return "", nil
	}

	changes, err := r.sources.Recent(ctx, root, kb.Folder, since)
	if err != nil || len(changes.Recent) == 0 {
		return "", nil
	}

	// The check itself reports a cancellation, and an answer from here mustn't
	// depend on it.
	ctx = context.WithoutCancel(ctx)

	return root, func(page string) bool {
		// A removed page leaves its trace in the nearest folder that still exists.
		for name := page; name != "." && fs.ValidPath(name); name = path.Dir(name) {
			if changes.Recent[name] || r.sources.Exists(ctx, root, name) {
				return changes.Recent[name]
			}
		}

		return false
	}
}
