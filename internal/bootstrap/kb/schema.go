// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitsnapshot"
	"go.tbhb.dev/afakt/internal/adapter/outbound/kbcue"
	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
	"go.tbhb.dev/afakt/internal/domain/kblint/rules"
)

const sharedSchema = "docs/cue/shared.cue"

// readSchemas returns a view's schema files under the names that kbcue.Compile expects.
func readSchemas(ctx context.Context, snapshot *gitsnapshot.Snapshot) (map[string][]byte, error) {
	// A Bazel test tree has copies of the two shared files in other places.
	checkout := []string{
		"rules/docs/schemas/docs.cue", "rules/docs/schemas/frontmatter.schema.json",
	}
	copied := []string{sharedSchema, "docs/frontmatter.schema.json"}

	var shared []string

	for _, name := range slices.Concat(checkout, copied) {
		if ok, _ := snapshot.Has(ctx, name); ok {
			shared = append(shared, name)
		}
	}

	names, err := snapshot.List(ctx, "docs/cue/")
	if err != nil {
		return nil, fmt.Errorf("list schemas: %w", err)
	}

	if !slices.Equal(shared, checkout) && !slices.Equal(shared, copied) {
		return nil, fmt.Errorf("%w: want the files %q or %q, and found %q",
			kbcue.ErrSchema, checkout, copied, shared)
	}

	names = slices.DeleteFunc(names, func(name string) bool {
		return path.Dir(name) != "docs/cue" || path.Ext(name) != ".cue" || name == sharedSchema
	})

	files, err := snapshot.ReadAll(ctx, append(names, shared...))
	if err != nil {
		return nil, fmt.Errorf("read schemas: %w", err)
	}

	for index, name := range shared {
		data := files[name]
		delete(files, name)
		files[copied[index]] = data
	}

	return files, nil
}

// compileSchemas compiles a view's schemas with the built-in rules.
func compileSchemas(ctx context.Context, snapshot *gitsnapshot.Snapshot) (*kbcue.Schema, error) {
	files, err := readSchemas(ctx, snapshot)
	if err != nil {
		return nil, err
	}

	set, err := kblint.NewSet(rules.All()...)
	if err != nil {
		return nil, fmt.Errorf("initialize rules: %w", err)
	}

	schema, err := kbcue.Compile(files, set)
	if err != nil {
		return nil, fmt.Errorf("compile schemas: %w", err)
	}

	return schema, errors.Join(ctx.Err())
}

// loadKinds sets the kinds of a view's pages from the schemas in that view.
// Without pages, it doesn't need any schemas.
func loadKinds(ctx context.Context, snapshot *gitsnapshot.Snapshot, corpus *kb.Corpus) error {
	if len(corpus.Pages) == 0 {
		return nil
	}

	schema, err := compileSchemas(ctx, snapshot)
	if err != nil {
		return err
	}

	setKinds(schema, corpus)

	return nil
}

// setKinds sets the kind of each readable page. It runs in one goroutine,
// because a CUE context isn't safe for several.
func setKinds(schema *kbcue.Schema, corpus *kb.Corpus) {
	for _, page := range corpus.Pages {
		if page.Unreadable == "" {
			page.Kind = schema.Kind(page)
		}
	}
}
