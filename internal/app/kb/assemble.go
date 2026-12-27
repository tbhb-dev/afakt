// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kbquery"
)

// Assemble reads the knowledge base of one commit.
func (r *Reader) Assemble(
	ctx context.Context, dir, rev string, code, ids []string,
) (kbquery.Context, error) {
	root, err := r.sources.Root(ctx, dir, "")
	if err != nil {
		return kbquery.Context{}, fmt.Errorf("load repository: %w", err)
	}

	dir, err = r.sources.Root(ctx, dir, ".")
	if err == nil {
		code, err = r.sources.Relative(ctx, kb.Paths{
			Root: root, Dir: dir, Names: code, ResolveLinks: false,
		})
	}

	if err != nil {
		return kbquery.Context{}, errors.Join(err)
	}

	commit, err := r.sources.ResolveCommit(ctx, root, rev)
	if err != nil {
		return kbquery.Context{}, fmt.Errorf("read repository revision: %w", err)
	}

	view, err := r.sources.Open(ctx, kb.ViewSpec{Root: root, Commit: commit, Kind: kb.CommitView})
	if err != nil {
		return kbquery.Context{}, fmt.Errorf("open repository commit: %w", err)
	}

	// A commit from before the knowledge base has no pages, and so covers nothing.
	then, err := r.load(ctx, view, "", noSchema)
	if err != nil && !errors.Is(err, errNoPages) {
		return kbquery.Context{}, err
	}

	texts, err := readTexts(ctx, view, then.corpus)
	if err != nil {
		return kbquery.Context{}, err
	}

	answer := kbquery.Assemble(then.corpus, texts, append(code, ids...))
	answer.Commit = commit

	return answer, nil
}
