// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbmarkdown_test

import (
	"os"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/kbmarkdown"
	"go.tbhb.dev/afakt/internal/domain/kb"
)

func TestParse(t *testing.T) {
	t.Parallel()

	src, err := os.ReadFile("testdata/page.mdx")
	if err != nil {
		t.Fatal(err)
	}

	for _, ending := range []string{"\n", "\r\n"} {
		page := kbmarkdown.Parse("a.mdx", []byte(strings.ReplaceAll(string(src), "\n", ending)))
		if page.Unreadable != "" || len(page.Headings) != 3 || len(page.Links) != 15 ||
			page.Headings[0].Title+"|"+page.Headings[1].Title != "A title|#literal" {
			t.Fatal(page.Unreadable, page.Headings, page.Links)
		}

		for key, want := range map[string]string{
			"meta.é": "'it''s'", "meta.next": "\"a\\nb\"", "items[0].file.missing": "path.go",
			"meta": "{é: 'it''s', next: \"a\\nb\"}", "summary": "|" + ending + "  line" + ending,
			"items": "- file: path.go", "items[0]": "file: path.go", "binary": "!!binary YQ==",
		} {
			checkSpan(t, page, page.Place(key), want)
		}

		checkSpan(t, page, page.Headings[0].At, "## A *title*")
		checkSpan(t, page, page.Headings[1].At, "#literal"+ending+"-----------")
		checkSpan(t, page, page.Headings[2].At, "##")

		sources := []string{
			"a.md", "pic.png", "[reference][ref]", "[ref][]", "[ref]", "[empty]",
			"[a]()", "[![i](p.png)]()", "p.png", "[![i]()]()", "![i]()",
			`[<a title="](">]()`, `[a\](]()`, "![empty image]()", "[angle](<>)",
		}

		const dest = "dest.md"

		targets := [15]string{"a.md", "pic.png", dest, dest, dest, 8: "p.png"}
		lengths := [15]int{4, 7, 16, 7, 5, 7, 8: 5}

		cursor := strings.Index(string(page.Source), "[a](a.md)")
		for index, source := range sources {
			start := cursor + strings.Index(string(page.Source[cursor:]), source)
			end := start + lengths[index]

			expected := kb.Link{Target: targets[index], At: kb.Span{Start: start, End: end}}
			if page.Links[index] != expected {
				t.Errorf("link %d = %v, want %v", index, page.Links[index], expected)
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
		checkFuzzPage(t, kbmarkdown.Parse("page.md", src))
		checkFuzzPage(t, kbmarkdown.Parse("page.mdx", src))
	})
}

func checkFuzzPage(t *testing.T, page *kb.Page) {
	t.Helper()

	src := page.Source
	for _, span := range page.Fields {
		_ = src[span.Start:span.End]
	}

	for _, h := range page.Headings {
		_ = src[h.At.Start:h.At.End]
	}

	for _, link := range page.Links {
		raw := string(src[link.At.Start:link.At.End])
		suffix := strings.TrimPrefix(string(src[link.At.Start:]), "!")

		if raw == "" && !strings.HasPrefix(suffix, "[") ||
			raw != link.Target && !strings.HasPrefix(strings.TrimPrefix(raw, "!"), "[") {
			t.Fatalf("%s: link %v in %q", page.Path, link, src)
		}
	}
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
