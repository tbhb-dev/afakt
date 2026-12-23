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

	src := "---\nmeta: {é: 'it''s', next: \"a\\nb\"}\nitems:\n  - file: path.go\nsummary: |\n  line\n" +
		"binary: !!binary YQ==\n---\n" +
		"import Thing from './thing'\n\n<Thing>\n## A *title*\n</Thing>\n\n" +
		"#literal\n-----------\n\n##\n\n" +
		"[a](a.md) ![image](pic.png) [reference][ref] [ref][] [ref] [empty] [a]() [![i](p.png)]()\n" +
		"[![i]()]() [<a title=\"](\">]() [a\\](]() ![empty image]() [angle](<>)\n\n" +
		"[ref]: dest.md\n[empty]: <>\n\n" +
		"`[ignored](bad.md)`\n\n~~~\n# nope\n[x](bad.md)\n~~~\n"
	for _, ending := range []string{"\n", "\r\n"} {
		page := kbmarkdown.Parse("a.mdx", []byte(strings.ReplaceAll(src, "\n", ending)))
		if page.Unreadable != "" || len(page.Headings) != 3 || len(page.Links) != 15 {
			t.Fatal(page.Unreadable, page.Headings, page.Links)
		}

		for key, want := range map[string]string{
			"meta.é": "'it''s'", "meta.next": "\"a\\nb\"", "items[0].file.missing": "path.go",
			"meta": "{é: 'it''s', next: \"a\\nb\"}", "summary": "|" + ending + "  line" + ending,
			"items": "- file: path.go", "items[0]": "file: path.go", "binary": "!!binary YQ==",
		} {
			checkSpan(t, page, page.Place(key), want)
		}

		if page.Headings[0].Title+"|"+page.Headings[1].Title != "A title|#literal" {
			t.Fatal(page.Headings)
		}

		checkSpan(t, page, page.Headings[0].At, "## A *title*")
		checkSpan(t, page, page.Headings[1].At, "#literal"+ending+"-----------")
		checkSpan(t, page, page.Headings[2].At, "##")

		cursor := strings.Index(string(page.Source), "[a](a.md)")
		for i, want := range []struct{ target, raw, emptyAt string }{
			{"a.md", "a.md", ""}, {"pic.png", "pic.png", ""}, {"dest.md", "[reference][ref]", ""},
			{"dest.md", "[ref][]", ""}, {"dest.md", "[ref]", ""}, {"", "[empty]", ""},
			{"", "", "[a]()"}, {"", "", "[![i](p.png)]()"}, {"p.png", "p.png", ""},
			{"", "", "[![i]()]()"}, {"", "", "![i]()"}, {"", "", `[<a title="](">]()`},
			{"", "", `[a\](]()`}, {"", "", "![empty image]()"}, {"", "", "[angle](<>)"},
		} {
			start := cursor + strings.Index(string(page.Source[cursor:]), want.raw+want.emptyAt)
			end := start + len(want.raw)
			if expected := (kb.Link{Target: want.target, At: kb.Span{Start: start, End: end}}); page.Links[i] != expected {
				t.Errorf("link %d = %v, want %v", i, page.Links[i], expected)
			}
			cursor = max(start+1, end)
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
		for _, name := range []string{"page.md", "page.mdx"} {
			page := kbmarkdown.Parse(name, src)
			for _, span := range page.Fields {
				_ = src[span.Start:span.End]
			}

			for _, h := range page.Headings {
				_ = src[h.At.Start:h.At.End]
			}

			for _, link := range page.Links {
				raw := string(src[link.At.Start:link.At.End])
				invalidEmpty := raw == "" && !strings.HasPrefix(strings.TrimPrefix(string(src[link.At.Start:]), "!"), "[")
				invalidTarget := raw != link.Target && !strings.HasPrefix(strings.TrimPrefix(raw, "!"), "[")
				if invalidEmpty || invalidTarget {
					t.Fatalf("%s: link span %v does not locate %q in %q", name, link.At, link.Target, src)
				}
			}
		}
	})
}

func TestUnreadable(t *testing.T) {
	t.Parallel()

	for _, src := range []string{
		"# No frontmatter", "---\nkey: value", "---\nkey: [\n---\n", "---\nkey: a\rnext: b\n---\n",
		"---\nkey: a\u0085next: b\n---\n", "---\nkey: a\u2028next: b\n---\n",
	} {
		page := kbmarkdown.Parse("page.md", []byte(src))
		if !strings.HasSuffix(page.Unreadable, ".") {
			t.Errorf("missing diagnostic for %q: %q", src, page.Unreadable)
		}
	}
}

func TestQuoted(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("some text ", (1<<20)/10+1)
	for _, value := range []string{`"` + long + `"`, `'` + long + `'`, `! "x"`} {
		page := kbmarkdown.Parse("page.md", []byte("---\nkey: "+value+"\n---\n"))
		if page.Unreadable != "" {
			t.Fatal(page.Unreadable)
		}

		checkSpan(t, page, page.Fields["key"], value)
	}
}
