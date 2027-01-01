// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint/rules"
)

// readNamed reads the files in which pages expect a name, all in one call,
// because each call for a commit starts Git.
func readNamed(ctx context.Context, view View, corpus *kb.Corpus) error {
	files, err := view.Read(ctx, rules.NamedFiles(corpus))
	if err != nil {
		return fmt.Errorf("read the files that pages name: %w", err)
	}

	corpus.Hold(files)

	return nil
}
