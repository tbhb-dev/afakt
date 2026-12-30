// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/kbquery"
)

// committed is the knowledge base of one commit.
type committed struct {
	loaded

	commit string // The full object ID.
	view   View
	paths  domain.Paths
}

// Assemble reads the knowledge base of one commit.
func (r *Reader) Assemble(
	ctx context.Context, dir, rev string, code, ids []string,
) (kbquery.Context, error) {
	paths, err := r.commitPaths(ctx, dir)
	if err != nil {
		return kbquery.Context{}, err
	}

	paths.Names = code

	code, err = r.sources.Relative(ctx, paths)
	if err != nil {
		return kbquery.Context{}, errors.Join(err)
	}

	// A commit from before the knowledge base has no pages, and so covers nothing.
	then, err := r.openCommit(ctx, paths, rev)
	if err != nil && !errors.Is(err, errNoPages) {
		return kbquery.Context{}, err
	}

	texts, err := readTexts(ctx, then.view, then.corpus)
	if err != nil {
		return kbquery.Context{}, err
	}

	answer := kbquery.Assemble(then.corpus, texts, append(code, ids...))
	answer.Commit = then.commit

	return answer, nil
}

// commitPaths says where paths start for a command that reads a commit. The commit
// can have other links than the disk, so nobody follows those.
func (r *Reader) commitPaths(ctx context.Context, dir string) (domain.Paths, error) {
	root, err := r.sources.Root(ctx, dir, "")
	if err != nil {
		return domain.Paths{}, fmt.Errorf("load repository: %w", err)
	}

	dir, err = r.sources.Root(ctx, dir, ".")
	if err != nil {
		return domain.Paths{}, errors.Join(err)
	}

	return domain.Paths{Root: root, Dir: dir, Names: nil, ResolveLinks: false}, nil
}

// openCommit reads the whole commit that rev names. A commit without pages is
// returned with errNoPages.
func (r *Reader) openCommit(
	ctx context.Context,
	paths domain.Paths,
	rev string,
) (committed, error) {
	commit, err := r.sources.ResolveCommit(ctx, paths.Root, rev)
	if err != nil {
		return committed{}, revisionError{fmt.Errorf("read repository revision: %w", err)}
	}

	view, err := r.sources.Open(ctx, domain.ViewSpec{
		Root: paths.Root, Commit: commit, Kind: domain.CommitView,
	})
	if err != nil {
		return committed{}, fmt.Errorf("open repository commit: %w", err)
	}

	pages, err := r.load(ctx, view, "", noSchema)
	if err != nil && !errors.Is(err, errNoPages) {
		return committed{}, err
	}

	return committed{loaded: pages, commit: commit, view: view, paths: paths}, err
}
