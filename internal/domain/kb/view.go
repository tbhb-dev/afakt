// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import "errors"

// ErrSchema reports invalid or incomplete schema inputs.
var ErrSchema = errors.New("invalid schema")

// ViewKind names the source of a view's files.
type ViewKind uint8

// A view shows a folder without Git, the files that Git tracks or could track
// on disk, the staged files, or the files of a commit.
const (
	DirectoryView ViewKind = iota
	WorktreeView
	IndexView
	CommitView
)

// ViewSpec selects a view of the repository at Root. Commit is for a CommitView.
type ViewSpec struct {
	Root   string
	Commit string
	Kind   ViewKind
}

// Paths holds names to turn into paths relative to Root. A name may be absolute
// or relative to Dir. ResolveLinks follows symbolic links, and without it only
// the spelling of a path counts.
type Paths struct {
	Root         string
	Dir          string
	Names        []string
	ResolveLinks bool
}

// Files holds contents by repository-relative name.
type Files struct{ Data map[string][]byte }

// Changes holds the repository-relative files and folders that changed recently.
type Changes struct{ Recent map[string]bool }
