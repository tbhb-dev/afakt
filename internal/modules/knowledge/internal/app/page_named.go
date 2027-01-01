// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
)

// checkNamed reads the files in which pages expect a name, and then checks the
// pages. It reads them all in one call, because each call for a commit starts Git.
func (l loaded) checkNamed(ctx context.Context, view View) ([]lint.Finding, error) {
	files, err := view.Read(ctx, lint.NamedFiles(l.corpus))
	if err != nil {
		return nil, fmt.Errorf("read the files that pages name: %w", err)
	}

	l.corpus.Hold(files)

	return l.check()
}
