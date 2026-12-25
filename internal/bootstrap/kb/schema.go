// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync/atomic"

	"go.tbhb.dev/afakt/internal/adapter/outbound/gitsnapshot"
	"go.tbhb.dev/afakt/internal/adapter/outbound/kbcue"
	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
	"go.tbhb.dev/afakt/internal/domain/kblint/rules"
)

// copiedSchema is where a Bazel test tree has the shared CUE file.
const copiedSchema = "docs/cue/shared.cue"

// readSchemas returns a view's schema files under their names in a checkout,
// because that's where somebody corrects them.
func readSchemas(ctx context.Context, snapshot *gitsnapshot.Snapshot) (map[string][]byte, error) {
	// A Bazel test tree has copies of the two shared files in other places.
	checkout := []string{
		"rules/docs/schemas/docs.cue", "rules/docs/schemas/frontmatter.schema.json",
	}
	copied := []string{copiedSchema, "docs/frontmatter.schema.json"}

	names, err := snapshot.List(ctx, "docs/cue/")
	if err != nil {
		return nil, fmt.Errorf("list schemas: %w", err)
	}

	absent := func(name string) bool {
		ok, _ := snapshot.Has(ctx, name)

		return !ok
	}
	present := func(name string) bool { return !absent(name) }

	found := slices.DeleteFunc(slices.Concat(checkout, copied), absent)
	missing := slices.DeleteFunc(slices.Clone(checkout), present)

	if copies := slices.DeleteFunc(slices.Clone(copied), present); len(copies) < len(missing) {
		missing = copies
	}

	if len(missing) > 0 {
		return nil, fmt.Errorf("%w: missing %s", kbcue.ErrSchema, strings.Join(missing, " and "))
	}

	if len(found) > len(checkout) {
		return nil, fmt.Errorf("%w: only one copy of each may exist: %q", kbcue.ErrSchema, found)
	}

	names = slices.DeleteFunc(names, func(name string) bool {
		return path.Dir(name) != "docs/cue" || path.Ext(name) != ".cue" || name == copiedSchema
	})

	files, err := snapshot.ReadAll(ctx, append(names, found...))
	if err != nil {
		return nil, fmt.Errorf("read schemas: %w", err)
	}

	for index, name := range found {
		data := files[name]
		delete(files, name)
		files[checkout[index]] = data
	}

	return files, nil
}

// schemas compiles the schema files of one view as often as somebody needs them.
type schemas struct {
	set       *kblint.Set
	files     map[string][]byte
	relations []string                     // The names that the files declare.
	spare     atomic.Pointer[kbcue.Schema] // Compiled, and not in use.
}

// next returns a schema that no other caller has, because a CUE context isn't
// safe for several goroutines.
func (s *schemas) next() (*kbcue.Schema, error) {
	if schema := s.spare.Swap(nil); schema != nil {
		return schema, nil
	}

	schema, err := kbcue.Compile(s.files, s.set)
	if err != nil {
		return nil, fmt.Errorf("compile schemas: %w", err)
	}

	return schema, nil
}

// loadSchemas reads the schemas of a view, and sets the kind of each readable page.
// Without pages, it doesn't need any schemas.
func loadSchemas(
	ctx context.Context, snapshot *gitsnapshot.Snapshot, corpus *kb.Corpus,
) (*schemas, error) {
	set, err := kblint.NewSet(rules.All()...)
	if err != nil {
		return nil, fmt.Errorf("initialize rules: %w", err)
	}

	result := new(schemas)
	result.set = set

	if len(corpus.Pages) == 0 {
		return result, nil
	}

	result.files, err = readSchemas(ctx, snapshot)
	if err != nil {
		return nil, err
	}

	schema, err := result.next()
	if err != nil {
		return nil, err
	}

	for _, page := range corpus.Pages {
		if page.Unreadable == "" {
			page.Kind = schema.Kind(page)
		}
	}

	result.relations = schema.Relations()
	result.spare.Store(schema)

	return result, errors.Join(ctx.Err())
}
