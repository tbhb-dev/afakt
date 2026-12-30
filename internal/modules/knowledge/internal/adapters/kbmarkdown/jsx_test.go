// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbmarkdown_test

import (
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/adapters/kbmarkdown"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
)

func TestJSXAttributes(t *testing.T) {
	t.Parallel()

	cases := []string{
		"<Example note=\"see\n[hidden](bad.md)\n\n# hidden\n\">",
		"<Example note='see\n[hidden](bad.md)\n# hidden\n'>",
		"<Example note={a > b ? \"[hidden](bad.md)\" : {nested: '}'}}>",
		"<Example note={`[hidden](bad.md) ${{nested: `>${' } '}`}}\n# hidden`}>",
		"<Example\n  flag\n  note={\n\n# hidden\n[hidden](bad.md)\n  }\n/>",
		"<Example {...{note: '[hidden](bad.md)'}}>",
		"{/* Don't `show\n\n[hidden](bad.md)\n\n## hidden\n\n~~~\n<Example note={ */}\n\n<Example>",
	}
	for _, tag := range cases {
		t.Run(tag, func(t *testing.T) {
			t.Parallel()

			for _, ending := range []string{"\n", "\r\n"} {
				src := strings.ReplaceAll("---\ntitle: é\n---\n\n"+tag+
					"\n\n## Téxt\n[visible](good.md)\n</Example>\n", "\n", ending)
				page := new(kbmarkdown.Parser).Parse("page.mdx", []byte(src))
				assertMarkdown(t, page, "good.md", "## Téxt")
			}
		})
	}
}

func TestJSXAmbiguity(t *testing.T) {
	t.Parallel()

	for _, prefix := range []string{
		"a < b", "<Example", "<Example note={", "<Example note=\"",
		"<Example # invalid", "{/*", "\\<Example note={", "<Example\n\n>",
		"`<Example note={`", "~~~\n<Example note={\n~~~",
		"    <Example note={",
	} {
		t.Run(prefix, func(t *testing.T) {
			t.Parallel()

			src := "---\ntitle: Example\n---\n\n" + prefix + "\n\n## Visible\n[visible](good.md)\n"
			page := new(kbmarkdown.Parser).Parse("page.mdx", []byte(src))
			assertMarkdown(t, page, "good.md", "## Visible")
		})
	}

	src := "---\ntitle: Example\n---\n\n<https://example.com>\n## `<Example note={1}>`\n"
	page := new(kbmarkdown.Parser).Parse("page.mdx", []byte(src))
	assertMarkdown(t, page, "https://example.com", "## `<Example note={1}>`")

	if len(page.Outline.Headings) != 1 || page.Outline.Headings[0].Title != "<Example note={1}>" {
		t.Fatal(page.Outline.Headings)
	}

	src = "---\ntitle: Example\n---\n\n<Example note={x > [visible](good.md)}>\n\n## Visible\n"
	assertMarkdown(t, new(kbmarkdown.Parser).Parse("page.md", []byte(src)), "good.md", "## Visible")
}

func TestJSXCodeBoundary(t *testing.T) {
	t.Parallel()

	for _, prefix := range []string{
		"~~~\n<Example note={\n~~~",
		"`<Example note={`",
		"\\<Example note={",
		"~~~\n{/*\n~~~",
		"`{/*`",
		"\\{/*",
	} {
		src := "---\ntitle: Example\n---\n\n" + prefix + "\n\n## Visible\n[visible](good.md)\n}> */}\n"
		page := new(kbmarkdown.Parser).Parse("page.mdx", []byte(src))
		assertMarkdown(t, page, "good.md", "## Visible")
	}
}

func TestJSXInline(t *testing.T) {
	t.Parallel()

	src := "---\ntitle: Example\n---\n\n[before](before.md) <Example note={x > '[hidden](bad.md)'}>" +
		"[inside](inside.md)</Example> [after](after.md)\n"

	page := new(kbmarkdown.Parser).Parse("page.mdx", []byte(src))
	if len(page.Links) != 3 {
		t.Fatal(page.Links)
	}

	for i, want := range []string{"before.md", "inside.md", "after.md"} {
		if page.Links[i].Target != want {
			t.Fatal(page.Links)
		}

		checkSpan(t, page, page.Links[i].At, want)
	}
}

func assertMarkdown(t *testing.T, page *domain.Page, link, heading string) {
	t.Helper()

	src := string(page.Source)
	linkStart := strings.Index(src, link)

	wantLink := domain.Link{
		Target: link,
		At:     domain.Span{Start: linkStart, End: linkStart + len(link)},
	}
	if len(page.Links) != 1 || page.Links[0] != wantLink {
		t.Errorf("links = %v, want %v", page.Links, wantLink)
	}

	start := strings.Index(src, heading)

	wantSpan := domain.Span{Start: start, End: start + len(heading)}
	if len(page.Outline.Headings) != 1 || page.Outline.Headings[0].At != wantSpan {
		t.Errorf("headings = %v, want span %v", page.Outline.Headings, wantSpan)
	}
}

func TestJSXLarge(t *testing.T) {
	t.Parallel()

	for _, body := range []string{
		strings.Repeat("<", 1<<20),
		"<Example note={" + strings.Repeat("<", 1<<20),
		"<Example note=\"" + strings.Repeat("<", 1<<20),
		strings.Repeat("{", 1<<20),
		strings.Repeat("{/*", (1<<20)/len("{/*")),
		strings.Repeat("<Example note={", (1<<20)/len("<Example note={")),
	} {
		src := []byte("---\ntitle: Example\n---\n" + body)
		start := time.Now()

		new(kbmarkdown.Parser).Parse("page.mdx", src)

		elapsed := time.Since(start)
		t.Logf("1 MiB with prefix %q: %s", body[:min(16, len(body))], elapsed)

		// Under a second when quiet. Time that grows with the square takes far longer.
		if elapsed > time.Minute {
			t.Fatalf("unexpectedly slow parse: %s", elapsed)
		}
	}
}
