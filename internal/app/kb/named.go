// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/kblint"
	"go.tbhb.dev/afakt/internal/domain/kblint/rules"
)

// checkNamed reads the files in which pages expect a name, and then checks the
// pages. It reads them all in one call, because each call for a commit starts Git.
func (l loaded) checkNamed(ctx context.Context, view View) ([]kblint.Finding, error) {
	files, err := view.Read(ctx, rules.NamedFiles(l.corpus))
	if err != nil {
		return nil, fmt.Errorf("read the files that pages name: %w", err)
	}

	l.corpus.Hold(files)

	return l.check()
}
