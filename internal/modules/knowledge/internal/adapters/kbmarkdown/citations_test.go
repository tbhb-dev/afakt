// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbmarkdown_test

import (
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/adapters/kbmarkdown"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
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
		name := strings.TrimSuffix(guidePath, ".md") + ".mdx"
		page := new(kbmarkdown.Parser).Parse(name, []byte(src))
		start := strings.LastIndex(src, ruleID)
		want := []domain.Citation{
			{
				ID: ruleID, At: domain.Span{Start: start, End: start + len(ruleID)},
				Key: "", InCode: true,
			},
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
			{"", "> PREFIX ID\n> ``begin\n> $ and $``\n"},
			{"", "PREFIX [link](../../rules/engineering/missing.yaml#@)\n"},
			{"", "PREFIX [link](/docs/src/rules/design/missing.yaml#@)\n"},
			{"", "PREFIX [link](/knowledge/design/rules/missing/#@)\n"},
			{"", "PREFIX [link](/knowledge/engineering/rules/sub/topic/index.md#@)\n"},
			{"", "PREFIX [**@**](../../rules/missing.yaml#ID)\n"},
			{"", "PREFIX [`@`](../../rules/missing.yaml#ID)\n"},
			{"title", "title: PREFIX ID `$`\n"},
			{"description", "description: |-\n  PREFIX ID\n  `$` and `$`\n"},
			{
				"x-afakt-scope",
				"x-afakt-retired-rules: [ID]\nx-afakt-scope: >-\n  PREFIX ID\n  `$` and [link](#@)\n",
			},
			{
				"x-afakt-rules.go-001.rule",
				"x-afakt-rules: {go-001: {rule: 'Use [`@`](topic.yaml#ID)'}}\n",
			},
			{"x-afakt-exceptions[0]", "x-afakt-exceptions:\n  - 'It''s ID `$`'\n"},
			{
				"x-afakt-rules.topic-001.reason",
				"x-afakt-rules: {topic-001: {reason: \"\\u00e9 ID `$`\"}}\n",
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
		assertCitations(run, new(kbmarkdown.Parser).Parse(name, []byte(src)), want)
	})
}

// @ marks a rule-link citation (InCode false); $ marks an inline-code citation (InCode true).
func markedCitations(marked, ruleID, key string) (string, []domain.Citation) {
	var (
		out  strings.Builder
		want []domain.Citation
	)

	for index := range len(marked) {
		if marked[index] != '@' && marked[index] != '$' {
			out.WriteByte(marked[index])

			continue
		}

		start := out.Len()
		out.WriteString(ruleID)
		span := domain.Span{Start: start, End: out.Len()}
		want = append(want, domain.Citation{
			ID: ruleID, At: span, Key: key, InCode: marked[index] == '$',
		})
	}

	return out.String(), want
}

func TestCitationUseAndFallback(t *testing.T) {
	t.Parallel()

	src := guideHead + "[ref][rule] [`go-002`](../../rules/topic.yaml#go-003) " +
		"[text](../../rules/engineering/go/testing.yaml#go-tesing-103) " +
		"[`go-tesing-103`](../../rules/engineering/go/testing.yaml#go-tesing-103)\n\n" +
		"[rule]: ../../rules/topic.yaml#go-001\n"
	page := new(kbmarkdown.Parser).Parse(guidePath, []byte(src))
	wantRef := domain.Span{Start: len(guideHead), End: len(guideHead) + len("[ref][rule]")}
	want := make([]domain.Citation, 1, 5)
	want[0] = domain.Citation{ID: "go-001", At: wantRef, Key: "", InCode: false}

	for _, item := range []struct {
		rule   string
		inCode bool
		after  string
	}{
		{"go-003", false, "#"},
		{"go-002", true, "`"},
		{"go-tesing-103", false, "#"},
		{"go-tesing-103", false, "[`"},
	} {
		start := strings.Index(src, item.after+item.rule) + len(item.after)
		span := domain.Span{Start: start, End: start + len(item.rule)}
		want = append(want, domain.Citation{ID: item.rule, At: span, Key: "", InCode: item.inCode})
	}

	assertCitations(t, page, want)

	for _, scalar := range []string{`"` + "`go-0" + `\x30` + "1`" + `"`, "*example"} {
		body := "type: Rules\nother: &example '`go-001`'\ntitle: " + scalar + "\n"
		page = new(kbmarkdown.Parser).Parse(rulesPath, []byte(body))
		citation := domain.Citation{
			ID:     "go-001",
			Key:    "title",
			At:     page.Place("title"),
			InCode: true,
		}
		assertCitations(t, page, []domain.Citation{citation})
		checkSpan(t, page, page.Citations[0].At, scalar)
	}
}

func assertCitations(test rapid.TB, page *domain.Page, want []domain.Citation) {
	test.Helper()

	if page.Unreadable != "" || !slices.Equal(page.Citations, want) {
		test.Logf("%s: %q", page.Path, page.Source)
		test.Fatalf("got %v, want %v (%s)", page.Citations, want, page.Unreadable)
	}
}
