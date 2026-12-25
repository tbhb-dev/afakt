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

// Query finds the files on disk that match every filter. A filter that can't be
// used is a *kbquery.UsageError, and fails before any file loads.
func Query(ctx context.Context, dir, tree string, filters []string) (kbquery.Answer, error) {
	var none kbquery.Answer

	_, err := kbquery.Run(kbquery.Input{Corpus: new(kb.Corpus), Filters: filters})
	if err != nil {
		return none, errors.Join(err)
	}

	root, err := sourceRoot(ctx, dir, tree)
	if err != nil {
		return none, fmt.Errorf("load repository: %w", err)
	}

	loaded, err := loadViews(ctx, root, tree, "", false)
	if err != nil {
		return none, err
	}

	answer, err := kbquery.Run(kbquery.Input{Corpus: loaded.now, Filters: filters})

	return answer, errors.Join(err)
}
