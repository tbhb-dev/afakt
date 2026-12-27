// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/kb"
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

func (v memoryView) Has(_ context.Context, name string) (bool, error) {
	_, ok := v.files[name]

	return ok, nil
}

func (v memoryView) Read(_ context.Context, names []string) (kb.Files, error) {
	if slices.Contains(names, v.locked) {
		return kb.Files{Data: nil}, fs.ErrPermission
	}

	files := make(map[string][]byte, len(names))

	for _, name := range names {
		data, ok := v.files[name]
		if !ok {
			return kb.Files{Data: nil}, fs.ErrNotExist
		}

		files[name] = data
	}

	return kb.Files{Data: files}, nil
}

type plainParsers struct{}

//nolint:ireturn // The fake returns the interface that the reader asks for.
func (plainParsers) NewParser() Parser { return plainParsers{} }

func (plainParsers) Parse(name string, source []byte) *kb.Page {
	page := new(kb.Page)
	page.Path, page.Source = name, source

	return page
}

// One read covers all pages, and one bad page makes it fail.
func TestBulkReadOneBadPage(t *testing.T) {
	t.Parallel()

	const folder = "docs/src/content/docs/"

	view := memoryView{locked: folder + "b.md", files: map[string][]byte{
		folder + "a.md":     []byte("a"),
		folder + "b.md":     nil,
		folder + "c.md":     []byte("c"),
		folder + "empty.md": {},

		"docs/src/pages/x/[id].astro": nil,
		readme:                        nil,
	}}

	raw := readCorpus(t.Context(), view, "")
	if raw.err != nil || raw.readErr == nil {
		t.Fatalf("got %v and %v, want only the bulk read to fail", raw.err, raw.readErr)
	}

	corpus, err := NewReader(nil, plainParsers{}, nil).buildCorpus(t.Context(), raw)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"a.md": "", "b.md": fs.ErrPermission.Error(), "c.md": "", "empty.md": "Page is empty.",
	}

	got := make(map[string]string)
	for _, page := range corpus.Pages {
		got[page.Path[len(folder):]] = page.Unreadable
	}

	if len(got) != len(want) || len(corpus.Files) != 6 ||
		!slices.Equal(corpus.SitePages, []string{"x/[id].astro"}) {
		t.Fatalf("got pages %v, files %q and site pages %q", got, corpus.Files, corpus.SitePages)
	}

	for name, message := range want {
		if got[name] != message {
			t.Errorf("%s: got %q, want %q", name, got[name], message)
		}
	}
}
