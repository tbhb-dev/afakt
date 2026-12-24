// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbcue

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/kb"
)

const testJSON = "docs/frontmatter.schema.json"

type errorFixture struct {
	Name   string            `json:"name"`
	Want   string            `json:"want"`
	Clear  bool              `json:"clear"`
	Delete []string          `json:"delete"`
	Set    map[string]string `json:"set"`
}

func mustRead(t *testing.T, p string) []byte {
	t.Helper()

	data, err := os.ReadFile(p) //nolint:gosec // Reads Bazel-declared schema fixtures.
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func repoSchemas(t *testing.T) map[string][]byte {
	t.Helper()

	root := filepath.Join("..", "..", "..", "..")

	entries, err := filepath.Glob(filepath.Join(root, "docs", "cue", "*.cue"))
	if err != nil || len(entries) == 0 {
		t.Fatalf("glob cue schemas: %v (%d)", err, len(entries))
	}

	files := map[string][]byte{testJSON: mustRead(t, filepath.Join(root, testJSON))}

	for _, src := range entries {
		files["docs/cue/"+filepath.Base(src)] = mustRead(t, src)
	}

	return files
}

func compileRepo(t *testing.T, extra map[string][]byte) *Schema {
	t.Helper()

	files := repoSchemas(t)
	maps.Copy(files, extra)

	schema, err := Compile(files, nil)
	if err != nil || schema == nil {
		t.Fatal(err)

		return new(Schema)
	}

	return schema
}

func TestCompileErrors(t *testing.T) {
	t.Parallel()

	var cases []errorFixture

	err := json.Unmarshal(mustRead(t, "testdata/cases.json"), &cases)
	if err != nil {
		t.Fatal(err)
	}

	for _, row := range cases {
		t.Run(row.Name, func(t *testing.T) {
			t.Parallel()

			files := repoSchemas(t)
			if row.Clear {
				clear(files)
			}

			for _, k := range row.Delete {
				delete(files, k)
			}

			for k, v := range row.Set {
				files[k] = []byte(v)
			}

			_, err := Compile(files, nil)
			if !errors.Is(err, ErrSchema) || !strings.Contains(err.Error(), row.Want) {
				t.Fatalf("err = %v, want ErrSchema containing %q", err, row.Want)
			}
		})
	}
}

func TestCompileAndRecordFolders(t *testing.T) {
	t.Parallel()

	extra := map[string][]byte{"docs/cue/example.cue": mustRead(t, "testdata/example.cue")}
	schema := compileRepo(t, extra)

	if schema.ctx == compileRepo(t, nil).ctx {
		t.Fatal("Compile reused cue.Context")
	}

	if len(schema.pages) < 19 || !schema.declared["How-to"] || schema.generic.Err() != nil {
		t.Fatalf("incomplete dispatch tables: pages=%d", len(schema.pages))
	}

	folders := schema.RecordFolders()

	if !slices.IsSorted(folders) {
		t.Fatalf("RecordFolders = %v, want sorted names", folders)
	}

	// Only the test's own schema declares "example"; the repository schemas
	// declare "requirements". Other folders may come and go in docs/cue.
	for _, name := range []string{"example", "requirements"} {
		if !slices.Contains(folders, name) {
			t.Fatalf("RecordFolders = %v, want %q", folders, name)
		}
	}

	before := slices.Clone(folders)

	folders[0] = "mutated"

	if !slices.Equal(schema.RecordFolders(), before) {
		t.Fatal("RecordFolders exposed internal slice")
	}

	if schema.Check(&kb.Page{}) != nil { //nolint:exhaustruct_v5 // Placeholder ignores page fields.
		t.Fatal("Check placeholder returned findings")
	}
}

func TestCompileOrderIndependent(t *testing.T) {
	t.Parallel()

	extra := map[string][]byte{"docs/cue/example.cue": mustRead(t, "testdata/example.cue")}
	first := compileRepo(t, extra)
	wantPages := slices.Sorted(maps.Keys(first.pages))
	wantFolders := first.RecordFolders()

	for attempt := range 32 {
		next := compileRepo(t, extra)
		gotPages := slices.Sorted(maps.Keys(next.pages))

		if !slices.Equal(gotPages, wantPages) || !maps.Equal(next.declared, first.declared) {
			t.Fatalf("compile %d: pages differ: got %v, want %v", attempt+1, gotPages, wantPages)
		}

		if got := next.RecordFolders(); !slices.Equal(got, wantFolders) {
			t.Fatalf(
				"compile %d: RecordFolders differ: got %v, want %v", attempt+1, got, wantFolders,
			)
		}
	}
}

func TestCompileReportsFirstInvalidSource(t *testing.T) {
	t.Parallel()

	const first = "docs/cue/a-invalid.cue"

	files := repoSchemas(t)
	files[first] = []byte("package docs\nbad {")
	files["docs/cue/z-invalid.cue"] = files[first]

	for attempt := range 32 {
		_, err := Compile(files, nil)
		if !errors.Is(err, ErrSchema) || !strings.Contains(err.Error(), "parse "+first+":") {
			t.Fatalf("compile %d: want parse error for %s, got %v", attempt+1, first, err)
		}
	}
}

func FuzzCompile(f *testing.F) {
	f.Add(
		[]byte("package docs\ngeneric: {}\npages: {Index: {}, Standard: {}}\nrecords: {}"),
		[]byte(`{"properties":{"type":{"enum":["Guide"]}}}`),
	)
	f.Add([]byte("package docs\nbad {"), []byte("{"))
	f.Fuzz(func(_ *testing.T, cueSrc, jsonSrc []byte) {
		schema, err := Compile(map[string][]byte{"docs/cue/a.cue": cueSrc, testJSON: jsonSrc}, nil)
		if err != nil {
			return
		}

		_ = schema.RecordFolders()
	})
}
