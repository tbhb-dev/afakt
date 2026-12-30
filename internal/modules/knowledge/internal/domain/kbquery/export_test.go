// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbquery_test

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"pgregory.net/rapid"

	kb "go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/modules/knowledge/internal/domain/kbquery"
)

// The pages of an export are the matching ones, once each and in the order of their
// paths, whatever the order of the corpus.
func TestExportAnyCorpus(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		tags := rapid.SliceOfN(rapid.Bool(), 1, 8).Draw(run, "tagged")
		pages := make([]*kb.Page, 0, len(tags))

		var want []string

		for index, tagged := range tags {
			page := file("p/"+strconv.Itoa(index)+".md", fruit, "", "", "")
			pages = append(pages, page)

			if tagged {
				page.Data["tags"], want = []any{"in"}, append(want, page.Path)
			}
		}

		input := kbquery.Input{Corpus: new(kb.Corpus), Relations: nil, Texts: nil}
		input.Corpus.Pages = rapid.Permutation(pages).Draw(run, "order")

		query, err := newQuery(input, []string{"tag:in"}, asIs)
		if err != nil || query == nil {
			run.Fatal(err)

			return
		}

		got := query.Export("c0ffee")

		var paths []string

		for _, page := range got.Pages {
			paths = append(paths, page.Path)
		}

		if !slices.Equal(paths, want) || got.Total != len(want) || got.Read != len(pages) ||
			kbquery.CheckReadable("c0ffee", input.Corpus) != nil {
			run.Fatalf("got %q, want %q", paths, want)
		}
	})
}

func TestCheckReadable(t *testing.T) {
	t.Parallel()

	latin, closed := new(kb.Page), new(kb.Page)
	latin.Path, latin.Body, closed.Path, closed.Unreadable = pear, []byte("\xe9"), broken, "Broken."

	err := kbquery.CheckReadable(
		"c0ffee",
		&kb.Corpus{Pages: []*kb.Page{closed, latin}, SitePages: nil, Files: nil},
	)
	if !errors.Is(err, kbquery.ErrUnreadable) || fmt.Sprint(err) !=
		"commit c0ffee has unreadable files: a/broken.md (Broken.), b/pear.md (The text isn't valid UTF-8.)" {
		t.Errorf("got %v", err)
	}
}
