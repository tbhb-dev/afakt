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

	place := r.places(ctx, kb.Paths{Root: root, Dir: dir, Names: nil, ResolveLinks: true},
		func(name string) bool { return r.sources.HasFolder(root, name) })

	query, err := newQuery(ctx, view, now, filters, place)
	if err != nil {
		return none, err
	}

	return query.Run(), nil
}

// newQuery adds each filter to a query of the pages of a view. It reads one filter
// only after it added the one before.
func newQuery(
	ctx context.Context, view View, pages loaded, filters []string,
	place func(kbquery.Filter) kbquery.Place,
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

		err = query.Add(filter, place(filter))
		if err != nil {
			return nil, errors.Join(err)
		}
	}

	return query, nil
}

// places says what the path of a filter means. A path starts at the folder of paths,
// and hasFolder knows the folders of the repository.
func (r *Reader) places(
	ctx context.Context, paths kb.Paths, hasFolder func(name string) bool,
) func(kbquery.Filter) kbquery.Place {
	return func(filter kbquery.Filter) kbquery.Place {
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
		place.Folder = hasFolder(place.Path)

		return place
	}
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
