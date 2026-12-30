// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/kbquery"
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

	now, err := r.load(ctx, view, domain.Folder+"/", noSchema)
	if err != nil {
		return none, err
	}

	paths := domain.Paths{Root: root, Dir: dir, Names: nil, ResolveLinks: true}

	query, err := r.newQuery(ctx, view, now, paths, r.sources, filters)
	if err != nil {
		return none, err
	}

	return query.Run(), nil
}

// folders says whether the files that a query reads have a folder.
type folders interface{ HasFolder(root, name string) bool }

// newQuery adds each filter to a query of the pages of a view. It reads one filter
// only after it added the one before. A path in a filter starts at the folder of paths.
func (r *Reader) newQuery(
	ctx context.Context,
	view View,
	pages loaded,
	paths domain.Paths,
	tree folders,
	filters []string,
) (*kbquery.Query, error) {
	texts, err := readTexts(ctx, view, pages.corpus)
	if err != nil {
		return nil, err
	}

	query, err := kbquery.NewQuery(kbquery.Input{
		Corpus: pages.corpus, Relations: pages.relations, Texts: texts,
	})
	if err != nil {
		return nil, errors.Join(err)
	}

	for _, text := range filters {
		filter, err := query.Parse(text)
		if err != nil {
			return nil, errors.Join(err)
		}

		err = query.Add(filter, r.place(ctx, paths, tree, filter))
		if err != nil {
			return nil, errors.Join(err)
		}
	}

	return query, nil
}

// place says what the path of a filter means.
func (r *Reader) place(
	ctx context.Context, paths domain.Paths, tree folders, filter kbquery.Filter,
) kbquery.Place {
	var place kbquery.Place
	if filter.Path == "" {
		return place
	}

	paths.Names = []string{filter.Path}

	names, err := r.sources.Relative(ctx, paths)
	if err != nil {
		place.Err = err

		return place
	}

	place.Path = names[0]
	place.Folder = tree.HasFolder(paths.Root, place.Path)

	return place
}

// readTexts reads the pieces of each type's text. Older commits don't have the
// file, and then no type has any.
func readTexts(
	ctx context.Context, view View, corpus *domain.Corpus,
) (map[string][]domain.Piece, error) {
	var texts map[string][]domain.Piece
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
