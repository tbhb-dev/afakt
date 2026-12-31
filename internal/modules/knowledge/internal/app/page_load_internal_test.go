// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
)

// memoryView has files in memory, and can't read the one named locked.
type memoryView struct {
	files  map[string][]byte
	locked string
}

func (v memoryView) List(_ context.Context, prefix string) ([]string, error) {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(v.files)), func(name string) bool {
		return !strings.HasPrefix(name, prefix)
	}), nil
}

func (v memoryView) Read(_ context.Context, names []string) (domain.Files, error) {
	if slices.Contains(names, v.locked) {
		return domain.Files{Data: nil}, fs.ErrPermission
	}

	files := make(map[string][]byte, len(names))

	for _, name := range names {
		data, ok := v.files[name]
		if !ok {
			return domain.Files{Data: nil}, fs.ErrNotExist
		}

		files[name] = data
	}

	return domain.Files{Data: files}, nil
}

// A page that nobody can read doesn't hide the others.
func TestLoadFiles(t *testing.T) {
	t.Parallel()

	view := memoryView{locked: "", files: map[string][]byte{
		docs + "b.md":                 []byte("{}"),
		docs + "_c.md":                nil,
		docs + "a.md":                 []byte("{}"),
		"docs/src/pages/x/[id].astro": nil,
		readme:                        nil,
	}}
	for name, text := range withSchemas(make(map[string]string)) {
		view.files[name] = []byte(text)
	}

	got, err := reader(nil).load(t.Context(), view, "", noSchema)
	if err != nil || got.corpus == nil {
		t.Fatal(err)
	}

	paths := make([]string, 0, len(got.corpus.Pages))
	for _, page := range got.corpus.Pages {
		paths = append(paths, page.Path)
	}

	if !slices.Equal(paths, []string{docs + "a.md", docs + "b.md"}) ||
		!slices.Equal(got.corpus.SitePages, []string{"x/[id].astro"}) ||
		len(got.corpus.Files) != len(view.files) {
		t.Errorf("got pages %q and %+v", paths, got.corpus)
	}

	view.locked = docs + "b.md"

	got, err = reader(nil).load(t.Context(), view, "", noSchema)
	if pages := got.corpus.Pages; err != nil ||
		pages[0].Unreadable+pages[1].Unreadable != fs.ErrPermission.Error() {
		t.Errorf("unreadable page: got %+v, %v", got.corpus.Pages, err)
	}
}

func TestSchemaFiles(t *testing.T) {
	t.Parallel()

	view := memoryView{locked: "", files: map[string][]byte{
		schemaFile: nil, sharedCUE: nil, sharedJSON: nil,
		"docs/cue/nested/ignored.cue": nil, "docs/cue/README.md": nil,
	}}

	files, err := readSchemas(t.Context(), view)
	names := slices.Sorted(maps.Keys(files.Data))

	if err != nil || !slices.Equal(names, []string{schemaFile, sharedCUE, sharedJSON}) {
		t.Errorf("got %q, %v", names, err)
	}

	delete(view.files, sharedJSON)

	_, err = readSchemas(t.Context(), view)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("without a shared file: got %v", err)
	}
}
