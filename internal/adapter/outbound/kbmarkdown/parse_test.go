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
	src := "---\nmeta: {é: 'it''s', next: \"a\\nb\"}\nitems:\n  - file: path.go\n---\n" +
		"import Thing from './thing'\n\n<Thing>\n\n## A *title*\n\nOther title\n-----------\n\n" +
		"[a](a.md) ![image](pic.png) [reference][ref] [ref][] [ref]\n\n[ref]: dest.md\n\n" +
		"`[ignored](bad.md)`\n\n~~~\n# nope\n[x](bad.md)\n~~~\n"
	for _, ending := range []string{"\n", "\r\n"} {
		input := strings.ReplaceAll(src, "\n", ending)
		p := kbmarkdown.Parse("a.mdx", []byte(input))
		if p.Unreadable != "" {
			t.Fatal(p.Unreadable)
		}
		for k, want := range map[string]string{"meta.é": "'it''s'", "meta.next": "\"a\\nb\"", "items[0].file": "path.go", "meta": "{é: 'it''s', next: \"a\\nb\"}"} {
			checkSpan(t, p, p.Fields[k], want)
		}
		if len(p.Headings) != 2 || len(p.Links) != 5 {
			t.Fatalf("headings=%v links=%v", p.Headings, p.Links)
		}
		if p.Headings[0].Title != "A title" || p.Headings[1].Title != "Other title" {
			t.Fatal(p.Headings)
		}
		checkSpan(t, p, p.Headings[0].At, "## A *title*")
		checkSpan(t, p, p.Headings[1].At, "Other title"+ending+"-----------")
		for i, want := range []string{"a.md", "pic.png", "dest.md", "dest.md", "dest.md"} {
			if p.Links[i].Target != want {
				t.Fatal(p.Links)
			}
			checkSpan(t, p, p.Links[i].At, want)
		}
	}
}

func checkSpan(t *testing.T, p *kb.Page, span kb.Span, want string) {
	t.Helper()
	if span.Start < 0 || span.End < span.Start || span.End > len(p.Source) {
		t.Fatalf("invalid span: %v", span)
	}
	if got := string(p.Source[span.Start:span.End]); got != want {
		t.Errorf("span %v = %q, want %q", span, got, want)
	}
}

func FuzzParse(f *testing.F) {
	f.Fuzz(func(t *testing.T, src []byte) {
		p := kbmarkdown.Parse("page.md", src)
		for _, span := range p.Fields {
			checkSpan(t, p, span, string(src[span.Start:span.End]))
		}
		for _, h := range p.Headings {
			checkSpan(t, p, h.At, string(src[h.At.Start:h.At.End]))
		}
		for _, l := range p.Links {
			checkSpan(t, p, l.At, l.Target)
		}
	})
}
