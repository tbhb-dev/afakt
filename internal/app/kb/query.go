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
// absolute or relative to dir. A filter that can't be used is a
// *kbquery.UsageError, and fails before any file loads unless that takes the files.
func (r *Reader) Query(
	ctx context.Context, dir, tree string, filters []string,
) (kbquery.Answer, error) {
	var none kbquery.Answer

	root, rootErr := r.sources.Root(ctx, dir, tree)

	_, err := r.prepare(ctx, root, dir, filters, kbquery.Input{
		Corpus: nil, Relations: nil, Texts: nil,
	})
	if err != nil {
		return none, err
	}

	if rootErr != nil {
		return none, fmt.Errorf("load repository: %w", rootErr)
	}

	loaded, err := r.loadView(ctx, r.loadCurrentRaw(ctx, root, tree, kb.Folder+"/"), true)
	if err != nil {
		return none, err
	}

	query, err := r.prepare(ctx, root, dir, filters, kbquery.Input{
		Corpus: loaded.now, Relations: loaded.schemas.relations, Texts: loaded.texts,
	})
	if err != nil {
		return none, err
	}

	return query.Run(), nil
}

// prepare adds the filters in their order, so the first wrong one is the error.
// Without files, it can't judge the target of a relation. So a later filter with
// a wrong form or path is reported before an earlier target that doesn't exist.
func (r *Reader) prepare(
	ctx context.Context, root, dir string, filters []string, input kbquery.Input,
) (*kbquery.Query, error) {
	query, err := kbquery.NewQuery(input)
	if err != nil {
		return nil, errors.Join(err)
	}

	for _, text := range filters {
		filter, err := query.Parse(text)
		if err != nil {
			return nil, errors.Join(err)
		}

		err = query.Add(filter, r.place(ctx, root, dir, filter))
		if err != nil {
			return nil, errors.Join(err)
		}
	}

	return query, nil
}

func (r *Reader) place(
	ctx context.Context, root, dir string, filter kbquery.Filter,
) kbquery.Place {
	place := kbquery.Place{Path: filter.Path, Folder: true, Err: nil}
	if filter.Path == "" || root == "" {
		return place // Without a root, that's what's wrong, and not the argument.
	}

	names, err := r.sources.Relative(ctx, kb.Paths{
		Root: root, Dir: dir, Names: []string{filter.Path}, ResolveLinks: true,
	})
	if err != nil {
		place.Err = err

		return place
	}

	place.Path = names[0]
	place.Folder = filter.Folder && r.sources.HasFolder(ctx, root, place.Path)

	return place
}

// readTexts reads the pieces of each type's text. Without the file, no type has any.
func readTexts(ctx context.Context, view View) (map[string][]kb.Piece, error) {
	ok, err := view.Has(ctx, textsFile)
	if !ok || err != nil {
		return nil, errors.Join(err)
	}

	files, err := view.Read(ctx, []string{textsFile})
	if err != nil {
		return nil, fmt.Errorf("load texts: %w", err)
	}

	var texts map[string][]kb.Piece

	err = json.Unmarshal(files.Data[textsFile], &texts)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", textsFile, err)
	}

	return texts, nil
}
