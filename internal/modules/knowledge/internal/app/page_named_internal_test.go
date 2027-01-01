// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
)

// counted records what each read of a view asks for, and can't read the file locked.
type counted struct {
	*repository

	reads  [][]string
	locked string
}

type countedView struct {
	View

	sources *counted
}

//nolint:ireturn // The interface Sources asks for a View.
func (c *counted) Open(ctx context.Context, spec domain.ViewSpec) (View, error) {
	view, err := c.repository.Open(ctx, spec)

	return countedView{View: view, sources: c}, err
}

func (v countedView) Read(ctx context.Context, names []string) (domain.Files, error) {
	v.sources.reads = append(v.sources.reads, names)
	if slices.Contains(names, v.sources.locked) {
		return domain.Files{Data: nil}, fs.ErrPermission
	}

	files, err := v.View.Read(ctx, names)

	return files, errors.Join(err)
}

// A check reads the files that pages name in one call, and no other file of code.
func TestLoadReadsNamedFiles(t *testing.T) {
	t.Parallel()

	sources := &counted{repository: onDisk(withSchemas(map[string]string{
		source: `{"Data": {"x-afakt-code": [{"file": "b.go", "names": ["Here", "Gone"]},
			{"file": "c.go"}], "x-afakt-tests": [{"test": "a_test.go#TestHere"}]}}`,
		docs + "other.md": `{"Data": {"x-afakt-code": [{"file": "b.go", "names": ["Here"]}]}}`,
		"a_test.go":       "func TestHere(t) {}", "b.go": "func Here() {}",
		"c.go": "", "unnamed.go": "",
	})), reads: nil, locked: ""}

	report, _, err := reader(sources).Load(t.Context(), "", "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	checkPagesByRule(t, report, map[lint.Name]string{"name.missing": source})

	// The pages, the schemas, and the named files.
	named := []string{"a_test.go", "b.go"}
	if len(sources.reads) != 3 || !slices.Equal(sources.reads[2], named) {
		t.Errorf("read %q", sources.reads)
	}

	sources.locked = "b.go"

	_, _, err = reader(sources).Load(t.Context(), "", "", nil, nil)
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("a named file that nobody can read: %v", err)
	}
}
