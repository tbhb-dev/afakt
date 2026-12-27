// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"context"
	"errors"
	"slices"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kbquery"
)

const (
	noForm  = "Fruit"
	above   = "../x"
	outside = "folder:" + above
	noPlace = "folder:typo"
	inside  = "code:cmd"
)

var (
	errNoRoot  = errors.New("no repository")
	errOutside = errors.New("outside")
)

// askedSources knows no folder, and records the paths that somebody asks for.
type askedSources struct {
	Sources

	root  string
	asked []string
}

func (s *askedSources) Root(context.Context, string, string) (string, error) {
	if s.root == "" {
		return "", errNoRoot
	}

	return s.root, nil
}

func (s *askedSources) Relative(_ context.Context, paths kb.Paths) ([]string, error) {
	s.asked = append(s.asked, paths.Names...)
	if paths.Names[0] == above {
		return nil, errOutside
	}

	return paths.Names, nil
}

func (s *askedSources) HasFolder(context.Context, string, string) bool { return false }

// The first wrong filter is the error, and nobody looks up the paths after it.
func TestFirstInvalidFilter(t *testing.T) {
	t.Parallel()

	const form = `"Fruit" isn't a filter. Write NAME:VALUE, such as tag:docs`

	for _, row := range []struct {
		filters []string
		want    string
		asked   []string
	}{
		{[]string{noForm, outside}, form, nil},
		{[]string{outside, noForm}, "folder: outside", []string{above}},
		{[]string{inside, noForm, outside}, form, []string{"cmd"}},
		{[]string{noPlace, outside}, "folder: no folder has the path typo", []string{"typo"}},
		{[]string{outside, noPlace}, "folder: outside", []string{above}},
	} {
		sources := &askedSources{Sources: nil, root: "/repository", asked: nil}

		_, err := NewReader(sources, nil, nil).Query(t.Context(), "", "", row.filters)

		usage, ok := errors.AsType[*kbquery.UsageError](err)
		if !ok || usage.Message != row.want || !slices.Equal(sources.asked, row.asked) {
			t.Errorf("%q: got %v after asking for %q", row.filters, err, sources.asked)
		}
	}
}

// Without a root, only the form of a filter can be wrong, and not its path.
func TestBadRootAndFilters(t *testing.T) {
	t.Parallel()

	for _, row := range []struct {
		filters []string
		usage   bool
	}{
		{[]string{outside}, false},
		{[]string{noPlace, inside}, false},
		{[]string{outside, noForm}, true},
		{[]string{noForm, outside}, true},
	} {
		sources := new(askedSources)

		_, err := NewReader(sources, nil, nil).Query(t.Context(), "", "", row.filters)

		_, usage := errors.AsType[*kbquery.UsageError](err)
		if usage != row.usage || errors.Is(err, errNoRoot) == row.usage || sources.asked != nil {
			t.Errorf("%q: got %v after asking for %q", row.filters, err, sources.asked)
		}
	}
}
