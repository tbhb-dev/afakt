// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"errors"
	"io/fs"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
)

// A check reads the files that pages name in one call, and no other file of code.
func TestLoadReadsNamedFiles(t *testing.T) {
	t.Parallel()

	const named = "b.go"

	sources := &watched{repository: onDisk(withSchemas(map[string]string{
		source: `{"Data": {"x-afakt-code": [{"file": "b.go", "names": ["Here", "Gone"]},
			{"file": "c.go"}], "x-afakt-tests": [{"test": "a_test.go#TestHere"}]}}`,
		docs + "other.md": `{"Data": {"x-afakt-code": [{"file": "b.go", "names": ["Here"]}]}}`,
		"a_test.go":       "func TestHere(t) {}", named: "func Here() {}",
		"c.go": "", "unnamed.go": "",
	})), folders: nil, reads: nil, locked: ""}

	report, _, err := reader(sources).Load(t.Context(), "", "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	checkPagesByRule(t, report, map[lint.Name]string{"name.missing": source})

	// The pages, the schemas, and the named files.
	want := []string{"a_test.go", named}
	if len(sources.reads) != 3 || !slices.Equal(sources.reads[2], want) {
		t.Errorf("read %q", sources.reads)
	}

	sources.locked = named

	_, _, err = reader(sources).Load(t.Context(), "", "", nil, nil)
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("a named file that nobody can read: %v", err)
	}
}
