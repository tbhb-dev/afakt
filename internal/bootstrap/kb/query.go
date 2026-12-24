// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/kbquery"
)

// Query finds the files on disk that match every filter.
func Query(ctx context.Context, dir, tree string, filters []string) (kbquery.Answer, error) {
	var none kbquery.Answer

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
