// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kbquery"
)

const textsFile = "docs/src/records/texts.json"

// Query finds the files on disk that match every filter. Paths in filters may be
// absolute or relative to dir. A filter that can't be used is a *kbquery.UsageError.
func (r *Reader) Query(
	ctx context.Context, dir, tree string, filters []string,
) (kbquery.Answer, error) {
	var none kbquery.Answer

	root, err := r.sources.Root(ctx, dir, tree)
	if err != nil {
		return none, fmt.Errorf("load repository: %w", err)
	}

	view, err := r.openDisk(ctx, root, tree)
	if err != nil {
		return none, err
	}

	now, err := r.load(ctx, view, kb.Folder+"/", noSchema)
	if err != nil {
		return none, err
	}

	texts, err := readTexts(ctx, view, now.corpus)
	if err != nil {
		return none, err
	}

	query, err := kbquery.NewQuery(kbquery.Input{
		Corpus: now.corpus, Relations: now.relations, Texts: texts,
	})
	if err != nil {
		return none, errors.Join(err)
	}

	for _, text := range filters {
		filter, err := query.Parse(text)
		if err != nil {
			return none, errors.Join(err)
		}

		err = query.Add(filter, r.place(ctx, root, dir, filter))
		if err != nil {
			return none, errors.Join(err)
		}
	}

	return query.Run(), nil
}

func (r *Reader) place(
	ctx context.Context, root, dir string, filter kbquery.Filter,
) kbquery.Place {
	var place kbquery.Place
	if filter.Path == "" {
		return place
	}

	names, err := r.sources.Relative(ctx, kb.Paths{
		Root: root, Dir: dir, Names: []string{filter.Path}, ResolveLinks: true,
	})
	if err != nil {
		place.Err = err

		return place
	}

	place.Path = names[0]
	place.Folder = r.sources.HasFolder(root, place.Path)

	return place
}

// readTexts reads the pieces of each type's text. Older commits don't have the
// file, and then no type has any.
func readTexts(
	ctx context.Context, view View, corpus *kb.Corpus,
) (map[string][]kb.Piece, error) {
	var texts map[string][]kb.Piece
	if !corpus.HasFile(textsFile) {
		return texts, nil
	}

	files, err := view.Read(ctx, []string{textsFile})
	if err != nil {
		return nil, fmt.Errorf("load texts: %w", err)
	}

	err = json.Unmarshal(files.Data[textsFile], &texts)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", textsFile, err)
	}

	return texts, nil
}
