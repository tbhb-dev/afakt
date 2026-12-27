// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package kb checks, queries and collects the knowledge base of a repository.
package kb

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

// Reader reads one view of a repository for each command.
type Reader struct {
	sources Sources
	parsers Parsers
	schemas Schemas
}

// NewReader returns a reader of the repositories that sources finds.
func NewReader(sources Sources, parsers Parsers, schemas Schemas) *Reader {
	return &Reader{sources: sources, parsers: parsers, schemas: schemas}
}

// Sources finds repositories and opens views of them.
type Sources interface {
	// Root returns the root of the checkout that has dir. With tree, which may be
	// relative to dir, the root is that folder, and Git isn't asked.
	Root(ctx context.Context, dir, tree string) (string, error)
	// Relative returns slash paths relative to a root, in the order of their
	// names. A path outside the root is an error.
	Relative(ctx context.Context, paths kb.Paths) ([]string, error)
	Open(ctx context.Context, spec kb.ViewSpec) (View, error)
	// ResolveCommit returns the full object ID of a commit.
	ResolveCommit(ctx context.Context, root, rev string) (string, error)
	// MergeBase returns the common ancestor of HEAD and rev.
	MergeBase(ctx context.Context, root, rev string) (string, error)
	HasFolder(ctx context.Context, root, name string) bool
	// Recent lists what changed below a folder after since, and the folder itself.
	Recent(ctx context.Context, root, folder string, since time.Time) (kb.Changes, error)
	// Exists reports whether a file or folder is on disk now.
	Exists(ctx context.Context, root, name string) bool
}

// View shows the files that a repository had when somebody opened the view.
type View interface {
	// List returns the names that start with a prefix, in order.
	List(ctx context.Context, prefix string) ([]string, error)
	// Has reports whether the view has a file with exactly this name.
	Has(ctx context.Context, name string) (bool, error)
	// Read returns the contents of every named file, or an error.
	Read(ctx context.Context, names []string) (kb.Files, error)
}

// Parsers makes parsers.
type Parsers interface {
	NewParser() Parser
}

// Parser reads a page or record. Only one goroutine may use it.
type Parser interface {
	Parse(name string, source []byte) *kb.Page
}

// Schemas compiles the schema files of a view.
type Schemas interface {
	Compile(files kb.Files, set *kblint.Set) (Schema, error)
}

// Schema evaluates pages and records. Only one goroutine may use it.
type Schema interface {
	Kind(page *kb.Page) kb.Kind
	Relations() []string
	Check(page *kb.Page) []kblint.Failure
}
