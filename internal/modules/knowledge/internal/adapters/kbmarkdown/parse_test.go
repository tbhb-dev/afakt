// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbmarkdown_test

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/adapters/kbmarkdown"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
)

const (
	listBlock      = "list"
	paragraphBlock = "paragraph"
)

func TestParse(t *testing.T) {
	t.Parallel()

	src, err := os.ReadFile("testdata/page.txt")
	if err != nil {
		t.Fatal(err)
	}

	for _, ending := range []string{"\n", "\r\n"} {
		text := strings.ReplaceAll(string(src), "\n", ending)
		page := new(kbmarkdown.Parser).Parse("a.mdx", []byte(text))

		if page.Unreadable != "" || len(page.Outline.Headings) != 3 || len(page.Links) != 15 ||
			page.Outline.Headings[0].Title+"|"+page.Outline.Headings[1].Title != "A title|#literal" {
			t.Fatal(page.Unreadable, page.Outline.Headings, page.Links)
		}

		for key, want := range map[string]string{
			"meta.é": "'it''s'", "meta.next": "\"a\\nb\"", "items[0].file.missing": "path.go",
			"meta": "{é: 'it''s', next: \"a\\nb\"}", "summary": "|" + ending + "  line" + ending,
			"items": "- file: path.go", "items[0]": "file: path.go", "binary": "!!binary YQ==",
		} {
			checkSpan(t, page, page.Place(key), want)
		}

		checkSpan(t, page, page.Outline.Headings[0].At, "## A *title*")
		checkSpan(t, page, page.Outline.Headings[1].At, "#literal"+ending+"-----------")
		checkSpan(t, page, page.Outline.Headings[2].At, "##")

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

			expected := domain.Link{Target: targets[index], At: domain.Span{Start: start, End: end}}
			if page.Links[index] != expected {
				t.Errorf("link %d = %v, want %v", index, page.Links[index], expected)
			}

			cursor = max(start+1, end)
		}
	}
}

// The expected outline follows the top-level children of remark's tree for both
// Markdown and MDX without JSX.
func TestOutline(t *testing.T) {
	t.Parallel()

	body := "Navigation.\n\n- [Home](home.md)\n\n## Café *guide* and `code`\n\n" +
		"| Name |\n| --- |\n| Example |\n\nAfter the table.\n\n" +
		"> ### Quoted\n\n- Item\n\n  ### Nested\n\n" +
		"### Empty\n\n# Late\n\n##\n\n~~~md\n# In code\n~~~\n"

	for _, name := range []string{"page.md", "page.mdx"} {
		for _, ending := range []string{"\n", "\r\n"} {
			src := strings.ReplaceAll("---\ntitle: é\n---\n\n"+body, "\n", ending)
			checkOutline(t, new(kbmarkdown.Parser).Parse(name, []byte(src)))
		}
	}
}

func checkOutline(t *testing.T, page *domain.Page) {
	t.Helper()

	want := []struct {
		level  int
		title  string
		line   string
		blocks []string
	}{
		{2, "Café guide and code", "## Café *guide* and `code`", []string{
			"table", paragraphBlock, "blockquote", listBlock,
		}},
		{3, "Empty", "### Empty", []string{}},
		{1, "Late", "# Late", []string{}},
		{2, "", "##", []string{"code"}},
	}

	outline := page.Outline
	if page.Unreadable != "" || len(outline.Headings) != len(want) {
		t.Fatal(page.Unreadable, outline)
	}

	if !slices.Equal(outline.Preamble, []string{paragraphBlock, listBlock}) {
		t.Fatal(outline.Preamble)
	}

	for i, heading := range outline.Headings {
		row := want[i]
		if heading.Level != row.level || heading.Title != row.title || heading.Blocks == nil ||
			!slices.Equal(heading.Blocks, row.blocks) {
			t.Errorf("heading %d = %v, want %v", i, heading, row)
		}

		checkSpan(t, page, heading.At, row.line)
	}
}

func TestOutlineBlockKinds(t *testing.T) {
	t.Parallel()

	src := "---\ntitle: Example\n---\n\n    indented code\n\n<!-- comment -->\n\n***\n\n" +
		"[ref]: example.md\n\n[^note]: Footnote.\n"
	page := new(kbmarkdown.Parser).Parse("page.md", []byte(src))
	want := []string{"code", "html", "thematicBreak", "definition", "footnoteDefinition"}

	if !slices.Equal(page.Outline.Preamble, want) || page.Outline.Headings == nil ||
		len(page.Outline.Headings) != 0 {
		t.Fatalf("outline = %v, want preamble %v and empty headings", page.Outline, want)
	}

	empty := new(kbmarkdown.Parser).Parse("page.md", []byte("---\ntitle: Example\n---\n")).Outline
	if empty.Preamble == nil || len(empty.Preamble) != 0 || empty.Headings == nil ||
		len(empty.Headings) != 0 {
		t.Fatalf("empty outline = %#v", empty)
	}
}

func TestOutlineJSX(t *testing.T) {
	t.Parallel()

	// Remark groups the entire component into one mdxJsxFlowElement.
	// The attribute-masked Markdown tree also exposes blocks inside JSX.
	src := "---\ntitle: Example\n---\n\n<Component note={`text\n\n# hidden\n[hidden](bad.md)`}>\n\n" +
		"## Visible\n\n- [inside](inside.md)\n\n</Component>\n"
	page := new(kbmarkdown.Parser).Parse("page.mdx", []byte(src))

	if !slices.Equal(page.Outline.Preamble, []string{paragraphBlock}) ||
		len(page.Outline.Headings) != 1 {
		t.Fatal(page.Outline)
	}

	heading := page.Outline.Headings[0]
	if heading.Title != "Visible" || heading.Level != 2 ||
		!slices.Equal(heading.Blocks, []string{listBlock, paragraphBlock}) {
		t.Fatal(heading)
	}

	assertMarkdown(t, page, "inside.md", "## Visible")
	checkSpan(t, page, heading.At, "## Visible")
}

func checkSpan(t *testing.T, page *domain.Page, span domain.Span, want string) {
	t.Helper()

	if got := string(page.Source[span.Start:span.End]); got != want {
		t.Errorf("span %v = %q, want %q", span, got, want)
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte("type: Rules\ntitle: 'See `go-001`'\n"))
	f.Add([]byte("---\ntitle: Guide\n---\n[`go-001`](topic.yaml#go-002)\n"))
	f.Fuzz(func(t *testing.T, src []byte) {
		checkFuzzPage(t, new(kbmarkdown.Parser).Parse("page.md", src))
		checkFuzzPage(t, new(kbmarkdown.Parser).Parse("page.mdx", src))
		checkFuzzPage(t, new(kbmarkdown.Parser).Parse(rulesPath, src))
	})
}

func checkFuzzPage(t *testing.T, page *domain.Page) {
	t.Helper()

	src := slices.Clip(page.Source)
	for _, span := range page.Fields {
		_ = src[span.Start:span.End]
	}

	checkFuzzOutline(t, page)

	for _, citation := range page.Citations {
		_ = src[citation.At.Start:citation.At.End]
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

func checkFuzzOutline(t *testing.T, page *domain.Page) {
	t.Helper()

	for _, heading := range page.Outline.Headings {
		_ = page.Source[heading.At.Start:heading.At.End]

		if heading.Blocks == nil {
			t.Fatalf("invalid outline heading %v in %q", heading, page.Source)
		}
	}
}

// The body has the bytes of the file, whatever they are.
func TestBody(t *testing.T) {
	t.Parallel()

	for _, want := range []string{"", "\nText.\n", "A\r\nB", "A\n---\nB\n", "\xff\x00\n"} {
		page := new(kbmarkdown.Parser).Parse("a.md", []byte("---\r\ntype: Guide\n---\n"+want))
		if page.Unreadable != "" || string(page.Body) != want {
			t.Errorf("%q: got %q, %s", want, page.Body, page.Unreadable)
		}
	}
}

func TestUnreadable(t *testing.T) {
	t.Parallel()

	for _, src := range []string{
		"# No frontmatter", "----\nkey: value\n---\n", "---\nkey: value", "---\nkey: [\n---\n", "---\nkey: a\rnext: b\n---\n",
		"---\nkey: a\u0085next: b\n---\n", "---\nkey: a\u2028next: b\n---\n",
	} {
		page := new(kbmarkdown.Parser).Parse("page.md", []byte(src))
		if !strings.HasSuffix(page.Unreadable, ".") {
			t.Errorf("missing diagnostic for %q: %q", src, page.Unreadable)
		}
	}
}

func TestRecordHasToBeMapping(t *testing.T) {
	t.Parallel()

	for _, src := range []string{"# Only a comment\n", "null\n", "- type: Need\n", "Need\n"} {
		page := new(kbmarkdown.Parser).Parse("a.yaml", []byte(src))
		if page.Unreadable != "Record must be a YAML mapping." {
			t.Errorf("%q: %q", src, page.Unreadable)
		}
	}
}

// Everything in a record is data, with or without the line that starts it.
func TestRecordFields(t *testing.T) {
	t.Parallel()

	for _, start := range []string{"", "---\n"} {
		src := start + "type: System\nitems:\n  - file: path.go\n"

		page := new(kbmarkdown.Parser).Parse("docs/src/systems/example.yaml", []byte(src))
		if page.Unreadable != "" || page.Type() != "System" || string(page.Source) != src {
			t.Fatalf("%q: %+v", src, page)
		}

		checkSpan(t, page, page.Place("type"), "System")
		checkSpan(t, page, page.Place("items[0].file"), "path.go")
	}
}

func TestQuoted(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("some text ", (1<<20)/10+1)
	for _, value := range []string{`"` + long + `"`, `'` + long + `'`, `! "x"`} {
		page := new(kbmarkdown.Parser).Parse("page.md", []byte("---\nkey: "+value+"\n---\n"))
		if page.Unreadable != "" {
			t.Fatal(page.Unreadable)
		}

		checkSpan(t, page, page.Fields["key"], value)
	}
}

func TestTimesKeepTheirText(t *testing.T) {
	t.Parallel()

	const text = "2026-12-22"

	page := new(kbmarkdown.Parser).Parse("a.md", []byte("---\n"+
		"updated: &day 2026-12-22\nsame: *day\n"+
		"at: [2026-12-22T10:00:00Z]\nquoted: \"2026-12-22\"\ncount: 2026\n---\n"))
	want := map[string]any{
		"updated": text, "same": text, "quoted": text, "count": 2026,
		"at": []any{"2026-12-22T10:00:00Z"},
	}

	if !reflect.DeepEqual(page.Data, want) {
		t.Errorf("data = %#v, want %#v", page.Data, want)
	}
}

func TestParserReuse(t *testing.T) {
	t.Parallel()

	reused := kbmarkdown.Parsers{}.NewParser()
	docs := []struct{ name, src string }{
		{"a.yaml", "type: Requirement\n"},
		{"b.md", "---\ntitle: One\n---\n\n## First\n\n[one](one.md)\n"},
		{
			"c.mdx",
			"---\ntitle: Two\n---\n\n<C x={`# hidden\n[h](h.md)`}>\n\n## Second\n\n[two](two.md)\n\n</C>\n",
		},
		{"d.md", "---\ntitle: Three\n---\n\n## Third\n\n[three](three.md)\n"},
	}

	for _, doc := range docs {
		got := reused.Parse(doc.name, []byte(doc.src))
		want := new(kbmarkdown.Parser).Parse(doc.name, []byte(doc.src))

		if got.Unreadable != want.Unreadable || !reflect.DeepEqual(got.Outline, want.Outline) ||
			!slices.Equal(got.Links, want.Links) {
			t.Fatalf("%s mismatch: got %+v, want %+v", doc.name, got, want)
		}
	}
}
