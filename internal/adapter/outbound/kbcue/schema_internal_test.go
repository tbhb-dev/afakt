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

	"cuelang.org/go/cue"

	"go.tbhb.dev/afakt/internal/domain/kblint"
	"go.tbhb.dev/afakt/internal/domain/kblint/rules"
)

type errorFixture struct {
	Name   string            `json:"name"`
	Want   string            `json:"want"`
	Clear  bool              `json:"clear"`
	Delete []string          `json:"delete"`
	Set    map[string]string `json:"set"`
}

func mustRead(tb testing.TB, p string) []byte {
	tb.Helper()

	data, err := os.ReadFile(p) //nolint:gosec // Reads Bazel-declared schema fixtures.
	if err != nil {
		tb.Fatal(err)
	}

	return data
}

func repoSchemas(tb testing.TB) map[string][]byte {
	tb.Helper()

	root := filepath.Join("..", "..", "..", "..")

	entries, err := filepath.Glob(filepath.Join(root, "docs", "cue", "*.cue"))
	if err != nil || len(entries) == 0 {
		tb.Fatalf("glob cue schemas: %v (%d)", err, len(entries))
	}

	files := map[string][]byte{
		typesFile: mustRead(tb, filepath.Join(root, "docs", "frontmatter.schema.json")),
	}

	for _, src := range entries {
		files["docs/cue/"+filepath.Base(src)] = mustRead(tb, src)
	}

	return files
}

func exampleSource(tb testing.TB) map[string][]byte {
	tb.Helper()

	return map[string][]byte{"docs/cue/example.cue": mustRead(tb, "testdata/example.cue")}
}

func ruleSet(tb testing.TB) *kblint.Set {
	tb.Helper()

	set, err := kblint.NewSet(rules.All()...)
	if err != nil {
		tb.Fatal(err)
	}

	return set
}

func compileRepo(tb testing.TB, extra map[string][]byte) *Schema {
	tb.Helper()

	files := repoSchemas(tb)
	maps.Copy(files, extra)

	return compile(tb, files)
}

func compile(tb testing.TB, files map[string][]byte) *Schema {
	tb.Helper()

	schema, err := Compile(files, ruleSet(tb))
	if err != nil || schema == nil {
		tb.Fatal(err)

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

			_, err := Compile(files, ruleSet(t))
			if !errors.Is(err, ErrSchema) || !strings.Contains(err.Error(), row.Want) {
				t.Fatalf("err = %v, want ErrSchema containing %q", err, row.Want)
			}
		})
	}
}

func TestCompileAndRecordFolders(t *testing.T) {
	t.Parallel()

	schema := compileRepo(t, exampleSource(t))

	if schema.ctx == compileRepo(t, nil).ctx {
		t.Fatal("Compile reused cue.Context")
	}

	if len(schema.pages) < 18 || !schema.declared["How-to"] || schema.generic.Err() != nil {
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
}

// Check skips a list of sections that it can't read, so nobody would see a mistake in one.
func TestSectionListsAreText(t *testing.T) {
	t.Parallel()

	for name, entry := range compileRepo(t, nil).pages {
		for _, part := range []string{"sections", "handling"} {
			var titles []string

			list := entry.LookupPath(cue.ParsePath("outline." + part))
			if list.Exists() && list.Decode(&titles) != nil {
				t.Errorf("%s: outline.%s isn't a list of text: %v", name, part, list)
			}
		}
	}
}

func TestRelations(t *testing.T) {
	t.Parallel()

	small := compile(t, map[string][]byte{
		"docs/cue/a.cue": mustRead(t, "testdata/minimal.cue"),
		"docs/cue/b.cue": []byte(
			`package docs, relations: {"made-of": says: "is made of", "eats": {}}`,
		),
		typesFile: []byte(`{"properties":{"type":{"enum":["Guide"]}}}`),
	})
	if got := small.Relations(); !slices.Equal(got, []string{"eats", "made-of"}) {
		t.Errorf("small schema: got %q", got)
	}

	// No file uses "superseded-by".
	got := compileRepo(t, nil).Relations()
	if !slices.Contains(got, "part-of") || !slices.Contains(got, "superseded-by") {
		t.Errorf("repository: got %q", got)
	}
}

func TestCompileOrderIndependent(t *testing.T) {
	t.Parallel()

	extra := exampleSource(t)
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
		if !errors.Is(err, ErrSchema) || !strings.Contains(err.Error(), first+":2:5: ") {
			t.Fatalf("compile %d: want parse error for %s, got %v", attempt+1, first, err)
		}
	}
}

func FuzzCompile(f *testing.F) {
	f.Add(
		mustRead(f, "testdata/minimal.cue"),
		[]byte(`{"properties":{"type":{"enum":["Guide"]}}}`),
	)
	f.Add([]byte("package docs\nbad {"), []byte("{"))
	f.Fuzz(func(_ *testing.T, cueSrc, jsonSrc []byte) {
		schema, err := Compile(map[string][]byte{"docs/cue/a.cue": cueSrc, typesFile: jsonSrc}, nil)
		if err != nil {
			return
		}

		_ = schema.RecordFolders()
	})
}
