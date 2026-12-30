// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/kbquery"
)

// revisionError is a failed lookup of the commit that a command reads.
type revisionError struct{ error }

func (e revisionError) Unwrap() error { return e.error }

// unfetchedError tells the caller of an export how to get a missing commit.
type unfetchedError struct{ revisionError }

// Hint is the command to run next.
func (unfetchedError) Hint() string { return "git fetch" }

// commitFolders finds the folders of a commit among its files. The disk can have others.
type commitFolders struct{ corpus *domain.Corpus }

// HasFolder reports whether the commit has a file below the folder.
func (c commitFolders) HasFolder(_, name string) bool {
	return name == "." || c.corpus.HasFile(name+"/")
}

// Export reads the pages and records of one commit that match every filter. A
// filter that can't be used is a *kbquery.UsageError.
func (r *Reader) Export(
	ctx context.Context, dir, rev string, filters []string,
) (kbquery.Export, error) {
	var none kbquery.Export

	paths, err := r.commitPaths(ctx, dir)
	if err != nil {
		return none, err
	}

	then, err := r.openCommit(ctx, paths, rev)
	if revision, ok := errors.AsType[revisionError](err); ok {
		err = unfetchedError{revision}
	}

	if err != nil {
		return none, err
	}

	// No filter can tell whether an unreadable file belongs to the export.
	err = kbquery.CheckReadable(then.commit, then.corpus)
	if err != nil {
		return none, errors.Join(err)
	}

	tree := commitFolders{then.corpus}

	query, err := r.newQuery(ctx, then.view, then.loaded, paths, tree, filters)
	if err != nil {
		return none, err
	}

	return query.Export(then.commit), nil
}
