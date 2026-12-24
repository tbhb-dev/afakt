// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/kbquery"
)

// Query finds the files on disk that match every filter. Paths in filters may be
// absolute or relative to dir. A filter that can't be used is a
// *kbquery.UsageError, and fails before any file loads unless that takes the files.
func Query(ctx context.Context, dir, tree string, filters []string) (kbquery.Answer, error) {
	var none kbquery.Answer

	root, rootErr := sourceRoot(ctx, dir, tree)
	resolve := func(argument string) (string, error) {
		if root == "" {
			return argument, nil // The root is what's wrong, and not the argument.
		}

		names, err := relativePages(root, dir, []string{argument})
		if err != nil {
			return "", err
		}

		return names[0], nil
	}
	input := kbquery.Input{Corpus: nil, Filters: filters, Path: resolve}

	_, err := kbquery.Run(input)
	if err != nil {
		return none, errors.Join(err)
	}

	if rootErr != nil {
		return none, fmt.Errorf("load repository: %w", rootErr)
	}

	_, now, _, err := loadViews(ctx, root, tree, "", false)
	if err != nil {
		return none, err
	}

	input.Corpus = now
	answer, err := kbquery.Run(input)

	return answer, errors.Join(err)
}
