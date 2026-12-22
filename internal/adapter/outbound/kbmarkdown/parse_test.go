// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbmarkdown_test

import (
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/kbmarkdown"
	"go.tbhb.dev/afakt/internal/domain/kb"
)

func TestParse(t *testing.T) {
	t.Parallel()

	src := "---\nmeta: {é: 'it''s', next: \"a\\nb\"}\nitems:\n  - file: path.go\nsummary: |\n  line\n---\n" +
		"import Thing from './thing'\n\n<Thing>\n\n## A *title*\n\n#literal\n-----------\n\n" +
		"[a](a.md) ![image](pic.png) [reference][ref] [ref][] [ref] [empty]\n\n[ref]: dest.md\n[empty]: <>\n\n" +
		"`[ignored](bad.md)`\n\n~~~\n# nope\n[x](bad.md)\n~~~\n"
	for _, ending := range []string{"\n", "\r\n"} {
		page := kbmarkdown.Parse("a.mdx", []byte(strings.ReplaceAll(src, "\n", ending)))
		if page.Unreadable != "" {
			t.Fatal(page.Unreadable)
		}

		for k, want := range map[string]string{
			"meta.é": "'it''s'", "meta.next": "\"a\\nb\"", "items[0].file": "path.go",
			"meta": "{é: 'it''s', next: \"a\\nb\"}", "summary": "|" + ending + "  line" + ending,
			"items": "- file: path.go", "items[0]": "file: path.go",
		} {
			checkSpan(t, page, page.Fields[k], want)
		}

		if len(page.Headings) != 2 || len(page.Links) != 6 {
			t.Fatalf("headings=%v links=%v", page.Headings, page.Links)
		}

		if page.Headings[0].Title+"|"+page.Headings[1].Title != "A title|#literal" {
			t.Fatal(page.Headings)
		}

		checkSpan(t, page, page.Headings[0].At, "## A *title*")
		checkSpan(t, page, page.Headings[1].At, "#literal"+ending+"-----------")

		const destination = "dest.md"
		for i, want := range []string{"a.md", "pic.png", destination, destination, destination, ""} {
			if page.Links[i].Target != want {
				t.Fatal(page.Links)
			}

			checkSpan(t, page, page.Links[i].At, want)
		}

		if page.Links[5].At.Start != strings.Index(string(page.Source), "<>")+1 {
			t.Fatal("empty reference destination is misplaced")
		}
	}
}

func checkSpan(t *testing.T, page *kb.Page, span kb.Span, want string) {
	t.Helper()

	if got := string(page.Source[span.Start:span.End]); got != want {
		t.Errorf("span %v = %q, want %q", span, got, want)
	}
}

func FuzzParse(f *testing.F) {
	f.Fuzz(func(t *testing.T, src []byte) {
		page := kbmarkdown.Parse("page.md", src)
		for _, span := range page.Fields {
			_ = src[span.Start:span.End]
		}

		for _, h := range page.Headings {
			_ = src[h.At.Start:h.At.End]
		}

		for _, l := range page.Links {
			checkSpan(t, page, l.At, l.Target)
		}
	})
}

func TestUnreadable(t *testing.T) {
	t.Parallel()

	for _, src := range []string{"# No frontmatter", "---\nkey: value", "---\nkey: [\n---\n"} {
		page := kbmarkdown.Parse("page.md", []byte(src))
		if !strings.HasSuffix(page.Unreadable, ".") {
			t.Errorf("missing diagnostic for %q: %q", src, page.Unreadable)
		}
	}
}
