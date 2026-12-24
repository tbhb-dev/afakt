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

	want := []string{"constraints", "example", "needs", "requirements", "systems"}
	if !slices.Equal(folders, want) {
		t.Fatalf("RecordFolders = %v, want %v", folders, want)
	}

	folders[0] = "mutated"

	if schema.RecordFolders()[0] != "constraints" {
		t.Fatal("RecordFolders exposed internal slice")
	}

	if schema.Check(&kb.Page{}) != nil { //nolint:exhaustruct_v5 // Placeholder ignores page fields.
		t.Fatal("Check placeholder returned findings")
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
