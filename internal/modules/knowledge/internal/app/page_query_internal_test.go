// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/kbquery"
)

const above = "../x"

var (
	errNoRoot  = errors.New("no repository")
	errOutside = errors.New("outside")
)

// The first wrong filter is the error, and nobody looks up the paths after it.
func TestFirstInvalidFilter(t *testing.T) {
	t.Parallel()

	const (
		noForm  = "Fruit"
		outside = "folder:" + above
		noPlace = "folder:typo"
		form    = `"Fruit" isn't a filter. Write NAME:VALUE, such as tag:docs`
	)

	for _, row := range []struct {
		filters []string
		want    string
		asked   int
	}{
		{[]string{noForm, outside}, form, 0},
		// A filter without a path needs no lookup.
		{[]string{"type:Fruit", noForm}, form, 0},
		{[]string{outside, noForm}, "folder: outside", 1},
		{[]string{"code:cmd", noForm, outside}, form, 1},
		{[]string{noPlace, outside}, "folder: no folder has the path typo", 1},
	} {
		sources := onDisk(withSchemas(map[string]string{source: "{}"}))

		_, err := reader(sources).Query(t.Context(), "", "", row.filters)

		usage, ok := errors.AsType[*kbquery.UsageError](err)
		if !ok || usage.Message != row.want || len(sources.asked) != row.asked {
			t.Errorf("%q: got %v after asking for %v", row.filters, err, sources.asked)
		}
	}
}
