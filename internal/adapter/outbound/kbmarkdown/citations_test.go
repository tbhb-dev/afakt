// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbmarkdown_test

import (
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/kbmarkdown"
	"go.tbhb.dev/afakt/internal/domain/kb"
)

const (
	guidePath = "docs/src/content/docs/guide.md"
	guideHead = "---\ntitle: Guide\n---\n"
	rulesHead = "type: Rules\n"
	rulesPath = "docs/src/rules/engineering/topic.yaml"
)

func TestCitationContexts(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		ruleID := rapid.StringMatching(`[a-z]{1,8}(-[a-z0-9]{1,8})?-[0-9]{3}`).Draw(run, "ID")
		hidden := rapid.SampledFrom([]string{
			"ID and xterm-256", "```json\n`ID`\n```", "    `ID`", "{/*\n`ID`\n*/}",
			"<Component note={`ID`} />", "<Component note={'[hidden](sample.yaml#ID)'} />",
			"<!-- `ID` -->", "[external](https://example.org/rule.yaml#ID)",
			"[external](//example.org/knowledge/design/rules/topic/#ID)", "[heading](#ID)",
			"`ID-py AID _ID ID_ 1ID CVE-2026-135844 C7 01mamewh9veqk8s1prfkcg48b9`",
			"`foo.ID ID.go ID/bar foo/ID`",
			"[other](../../systems/item.yaml#ID)",
			"[other](../../rules/../requirements/item.yaml#ID)",
			"[other](../../rules-extra/item.yaml#ID)",
		}).Draw(run, "hidden")
		fence := rapid.SampledFrom([]string{"`", "``", "```"}).Draw(run, "delimiter")
		punctuation := rapid.SampledFrom([]string{", here", ".", "!"}).Draw(run, "punctuation")
		src := "---\ntitle: Topic\n---\n\n" + strings.ReplaceAll(hidden, "ID", ruleID) +
			"\n\n" + fence + "ignore " + ruleID + punctuation + fence
		page := kbmarkdown.Parse(strings.TrimSuffix(guidePath, ".md")+".mdx", []byte(src))
		start := strings.LastIndex(src, ruleID)
		want := []kb.Citation{
			{ID: ruleID, At: kb.Span{Start: start, End: start + len(ruleID)}, Key: ""},
		}
		assertCitations(run, page, want)
	})
}

func TestCitationSpans(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		ruleID := rapid.StringMatching(`[a-z]{1,8}-[0-9]{3}`).Draw(run, "ID")
		prefix := rapid.SampledFrom([]string{"hello", "é λ", "it's λ"}).Draw(run, "prefix")
		ending := rapid.SampledFrom([]string{"\n", "\r\n"}).Draw(run, "line ending")
		example := rapid.SampledFrom([]struct{ key, src string }{
			{"", "> PREFIX ID\n> ``begin\n> @ and @``\n"},
			{"", "PREFIX [link](../../rules/engineering/missing.yaml#@)\n"},
			{"", "PREFIX [link](/docs/src/rules/design/missing.yaml#@)\n"},
			{"", "PREFIX [link](/knowledge/design/rules/missing/#@)\n"},
			{"", "PREFIX [link](/knowledge/engineering/rules/sub/topic/index.md#@)\n"},
			{"", "PREFIX [**@**](../../rules/missing.yaml#ID)\n"},
			{"", "PREFIX [`@`](../../rules/missing.yaml#ID)\n"},
			{"title", "title: PREFIX ID `@`\n"},
			{"description", "description: |-\n  PREFIX ID\n  `@` and `@`\n"},
			{
				"x-afakt-scope",
				"x-afakt-retired-rules: [ID]\nx-afakt-scope: >-\n  PREFIX ID\n  `@` and [link](#@)\n",
			},
			{
				"x-afakt-rules.go-001.rule",
				"x-afakt-rules: {go-001: {rule: 'Use [`@`](topic.yaml#ID)'}}\n",
			},
			{"x-afakt-exceptions[0]", "x-afakt-exceptions:\n  - 'It''s ID `@`'\n"},
			{
				"x-afakt-rules.topic-001.reason",
				"x-afakt-rules: {topic-001: {reason: \"\\u00e9 ID `@`\"}}\n",
			},
		}).Draw(run, "source")

		name, marked := guidePath, guideHead+example.src
		switch {
		case strings.HasPrefix(example.key, "x-afakt-"):
			name, marked = rulesPath, rulesHead+example.src
		case example.key != "":
			marked = "---\n" + example.src + "---\n"
		}

		marked = strings.NewReplacer("PREFIX", prefix, "ID", ruleID, "\n", ending).Replace(marked)
		src, want := markedCitations(marked, ruleID, example.key)
		assertCitations(run, kbmarkdown.Parse(name, []byte(src)), want)
	})
}

func markedCitations(marked, ruleID, key string) (string, []kb.Citation) {
	parts := strings.Split(marked, "@")
	want := make([]kb.Citation, 0, len(parts)-1)

	offset := 0
	for _, part := range parts[:len(parts)-1] {
		start := offset + len(part)
		offset = start + len(ruleID)
		span := kb.Span{Start: start, End: offset}
		want = append(want, kb.Citation{ID: ruleID, At: span, Key: key})
	}

	return strings.Join(parts, ruleID), want
}

func TestCitationUseAndFallback(t *testing.T) {
	t.Parallel()

	src := guideHead + "[ref][rule] [`go-002`](../../rules/topic.yaml#go-003)\n\n" +
		"[rule]: ../../rules/topic.yaml#go-001\n"
	page := kbmarkdown.Parse(guidePath, []byte(src))
	wantRef := kb.Span{Start: len(guideHead), End: len(guideHead) + len("[ref][rule]")}
	want := make([]kb.Citation, 1, 3)
	want[0] = kb.Citation{ID: "go-001", At: wantRef, Key: ""}

	for _, rule := range []string{"go-003", "go-002"} {
		start := strings.Index(src, rule)
		span := kb.Span{Start: start, End: start + len(rule)}
		want = append(want, kb.Citation{ID: rule, At: span, Key: ""})
	}

	assertCitations(t, page, want)

	for _, scalar := range []string{`"` + "`go-0" + `\x30` + "1`" + `"`, "*example"} {
		body := "type: Rules\nother: &example '`go-001`'\ntitle: " + scalar + "\n"
		page = kbmarkdown.Parse(rulesPath, []byte(body))
		citation := kb.Citation{ID: "go-001", Key: "title", At: page.Place("title")}
		assertCitations(t, page, []kb.Citation{citation})
		checkSpan(t, page, page.Citations[0].At, scalar)
	}
}

func assertCitations(test rapid.TB, page *kb.Page, want []kb.Citation) {
	test.Helper()

	if page.Unreadable != "" || !slices.Equal(page.Citations, want) {
		test.Logf("%s: %q", page.Path, page.Source)
		test.Fatalf("got %v, want %v (%s)", page.Citations, want, page.Unreadable)
	}
}
