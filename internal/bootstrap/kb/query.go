// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitsnapshot"
	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kbquery"
)

const textsFile = "docs/src/records/texts.json"

// Query finds the files on disk that match every filter. A filter that can't be
// used is a *kbquery.UsageError, and fails before any file loads.
func Query(ctx context.Context, dir, tree string, filters []string) (kbquery.Answer, error) {
	var none kbquery.Answer

	_, err := kbquery.Run(kbquery.Input{Corpus: new(kb.Corpus), Filters: filters, Texts: nil})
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

	texts, err := readTexts(ctx, loaded.snapshot)
	if err != nil {
		return none, err
	}

	answer, err := kbquery.Run(kbquery.Input{Corpus: loaded.now, Filters: filters, Texts: texts})

	return answer, errors.Join(err)
}

// readTexts reads the pieces of each type's text. Without the file, no type has any.
func readTexts(
	ctx context.Context,
	snapshot *gitsnapshot.Snapshot,
) (map[string][]kb.Piece, error) {
	ok, err := snapshot.Has(ctx, textsFile)
	if !ok || err != nil {
		return nil, errors.Join(err)
	}

	files, err := snapshot.ReadAll(ctx, []string{textsFile})
	if err != nil {
		return nil, fmt.Errorf("load texts: %w", err)
	}

	var texts map[string][]kb.Piece

	err = json.Unmarshal(files[textsFile], &texts)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", textsFile, err)
	}

	return texts, nil
}
