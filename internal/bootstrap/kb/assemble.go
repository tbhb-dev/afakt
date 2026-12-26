// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitsnapshot"
	"go.tbhb.dev/afakt/internal/domain/kbquery"
)

// Assemble reads the knowledge base of one commit.
func Assemble(ctx context.Context, dir, rev string, code, ids []string) (kbquery.Context, error) {
	root, err := gitsnapshot.Root(ctx, dir)
	if err != nil {
		return kbquery.Context{}, fmt.Errorf("load repository: %w", err)
	}

	dir, err = gitsnapshot.SourceRoot(ctx, dir, ".")
	if err == nil {
		code, err = gitsnapshot.RelativePaths(root, dir, code, false)
	}

	if err != nil {
		return kbquery.Context{}, err
	}

	commit, err := gitsnapshot.ResolveCommit(ctx, root, rev)
	if err != nil {
		return kbquery.Context{}, fmt.Errorf("read repository revision: %w", err)
	}

	snapshot, err := gitsnapshot.OpenCommit(ctx, root, commit)
	if err != nil {
		return kbquery.Context{}, fmt.Errorf("open repository commit: %w", err)
	}

	loaded, err := loadView(ctx, readCorpus(ctx, snapshot), true)
	if err != nil {
		return kbquery.Context{}, err
	}

	answer := kbquery.Assemble(loaded.now, loaded.texts, append(code, ids...))
	answer.Commit = commit

	return answer, errors.Join(ctx.Err())
}
