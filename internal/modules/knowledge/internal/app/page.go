// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package app checks, queries and collects the knowledge base of a repository.
package app

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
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
	Relative(ctx context.Context, paths domain.Paths) ([]string, error)
	Open(ctx context.Context, spec domain.ViewSpec) (View, error)
	// ResolveCommit returns the full object ID of a commit.
	ResolveCommit(ctx context.Context, root, rev string) (string, error)
	HasFolder(root, name string) bool
	// Recent lists what changed below a folder after since, and the folder itself.
	Recent(ctx context.Context, root, folder string, since time.Time) (domain.Changes, error)
	// Exists reports whether a file or folder is on disk now.
	Exists(root, name string) bool
}

// View shows the files that a repository had when somebody opened the view.
type View interface {
	// List returns the names that start with a prefix, in order.
	List(ctx context.Context, prefix string) ([]string, error)
	// Read returns the contents of every named file, or an error.
	Read(ctx context.Context, names []string) (domain.Files, error)
}

// Parsers makes parsers.
type Parsers interface {
	NewParser() Parser
}

// Parser reads a page or record. Only one goroutine may use it.
type Parser interface {
	Parse(name string, source []byte) *domain.Page
}

// Schemas compiles the schema files of a view.
type Schemas interface {
	Compile(files domain.Files, set *lint.Set) (Schema, error)
}

// Schema evaluates pages and records. Only one goroutine may use it.
type Schema interface {
	Kind(page *domain.Page) domain.Kind
	Relations() []string
	Check(page *domain.Page) []lint.Failure
}
