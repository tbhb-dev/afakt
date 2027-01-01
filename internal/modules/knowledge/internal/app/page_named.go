// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
)

// readNamed reads the files in which pages expect a name, all in one call,
// because each call for a commit starts Git.
func readNamed(ctx context.Context, view View, corpus *domain.Corpus) error {
	files, err := view.Read(ctx, lint.NamedFiles(corpus))
	if err != nil {
		return fmt.Errorf("read the files that pages name: %w", err)
	}

	corpus.Hold(files)

	return nil
}
