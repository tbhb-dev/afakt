// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitsnapshot"
	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kbquery"
)

const textsFile = "docs/src/records/texts.json"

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
	hasFolder := func(name string) bool {
		info, err := os.Stat(filepath.Join(root, name))

		return root == "" || err == nil && info.IsDir()
	}
	input := kbquery.Input{
		Corpus: nil, Filters: filters, Relations: nil,
		Path: resolve, HasFolder: hasFolder, Texts: nil,
	}

	_, err := kbquery.Run(input)
	if err != nil {
		return none, errors.Join(err)
	}

	if rootErr != nil {
		return none, fmt.Errorf("load repository: %w", rootErr)
	}

	loaded, err := loadViews(ctx, root, tree, "", false)
	if err != nil {
		return none, err
	}

	texts, err := readTexts(ctx, loaded.snapshot)
	if err != nil {
		return none, err
	}

	input.Corpus, input.Relations, input.Texts = loaded.now, loaded.schemas.relations, texts
	answer, err := kbquery.Run(input)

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
