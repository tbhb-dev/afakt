// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

// countingSchemas makes a new schema for each call.
type countingSchemas struct{}

type countedSchema struct {
	schemaFunc

	_ byte // Gives each schema its own address.
}

//nolint:ireturn // A fake compiler returns what the interface Schemas promises.
func (countingSchemas) Compile(kb.Files, *kblint.Set) (Schema, error) {
	return new(countedSchema), nil
}

// The workers ask at the same time, right after loading used the first schema.
func TestNextGivesEachCallerItsOwnSchema(t *testing.T) {
	t.Parallel()

	compiled := new(schemas)
	compiled.compiler = countingSchemas{}

	first, err := compiled.next()
	if err != nil {
		t.Fatal(err)
	}

	compiled.spare.Store(&first)

	var (
		group sync.WaitGroup
		got   [maxWorkers]Schema
	)

	for index := range got {
		group.Go(func() {
			schema, err := compiled.next()
			if err != nil {
				t.Error(err)
			}

			got[index] = schema
		})
	}

	group.Wait()

	callers := make(map[Schema]bool)
	for _, schema := range got {
		callers[schema] = true
	}

	if len(callers) != len(got) || !callers[first] {
		t.Errorf("%d schemas for %d callers; reused the first one: %v",
			len(callers), len(got), callers[first])
	}
}

// A Bazel test tree has copies of the shared files in other places.
func TestSchemaPlaces(t *testing.T) {
	t.Parallel()

	const (
		copiedCUE  = "docs/cue/shared.cue"
		copiedJSON = "docs/frontmatter.schema.json"
	)

	for _, row := range []struct {
		names []string // Beside schemaFile.
		want  string   // A part of the error.
	}{
		{[]string{sharedCUE, sharedJSON, "docs/cue/nested/ignored.cue", "docs/cue/README.md"}, ""},
		{[]string{copiedCUE, copiedJSON}, ""},
		{[]string{sharedCUE}, "missing " + sharedJSON},
		{[]string{copiedCUE, sharedJSON}, "missing " + sharedCUE},
		{[]string{copiedJSON}, "missing " + copiedCUE},
		{
			[]string{sharedCUE, sharedJSON, copiedCUE, copiedJSON},
			`["` + strings.Join([]string{sharedCUE, sharedJSON, copiedCUE, copiedJSON}, `" "`) + `"]`,
		},
	} {
		view := memoryView{files: map[string][]byte{schemaFile: nil}, locked: ""}
		for _, name := range row.names {
			view.files[name] = []byte(name)
		}

		files, err := readSchemas(t.Context(), view)
		if row.want != "" {
			if !errors.Is(err, kb.ErrSchema) || !strings.Contains(err.Error(), row.want) {
				t.Errorf("%q: got %v, want %s", row.names, err, row.want)
			}

			continue
		}

		// Both have their names in a checkout.
		names := slices.Sorted(maps.Keys(files.Data))
		if err != nil || !slices.Equal(names, []string{schemaFile, sharedCUE, sharedJSON}) ||
			string(files.Data[sharedCUE]) != row.names[0] ||
			string(files.Data[sharedJSON]) != row.names[1] {
			t.Errorf("%q: got %q, %v", row.names, names, err)
		}
	}
}
