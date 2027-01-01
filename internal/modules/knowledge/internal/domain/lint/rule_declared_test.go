// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package lint_test

import (
	"slices"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
)

// An Architecture page never passes with a requirement that only its text links.
func TestUndeclaredRequirement(t *testing.T) {
	t.Parallel()

	const folder = "docs/src/requirements/"

	rapid.Check(t, func(run *rapid.T) {
		requirements := []string{"a", "b", "c"}
		// The link to "limit" leads to a constraint, and the one to "gone" nowhere.
		names := rapid.SampledFrom(append(slices.Clone(requirements), "limit", "gone"))
		linked := rapid.SliceOfN(names, 0, 8).Draw(run, "linked")
		named := rapid.SliceOfDistinct(names, rapid.ID).Draw(run, "declared")
		kind := rapid.SampledFrom([]string{architectureType, "Index"}).Draw(run, typeKey)
		relation := rapid.SampledFrom([]string{"describes", "see-also"}).Draw(run, "relation")

		//nolint:exhaustruct_v5 // The rule reads the type, links, and relations.
		page := &domain.Page{Path: root + "page.md", Data: map[string]any{typeKey: kind}}
		corpus := &domain.Corpus{Pages: []*domain.Page{page}, SitePages: nil, Files: nil}

		//nolint:exhaustruct_v5 // A record needs only a path and a type.
		corpus.Pages = append(corpus.Pages, &domain.Page{
			Path: folder + "limit.yaml", Data: map[string]any{typeKey: "Constraint"},
		})

		for _, name := range requirements {
			//nolint:exhaustruct_v5 // A requirement needs only a path and a type.
			corpus.Pages = append(corpus.Pages, &domain.Page{
				Path: folder + name + ".yaml", Data: map[string]any{typeKey: requirementType},
			})
		}

		declared := make([]any, 0, len(named))
		for _, name := range named {
			declared = append(declared, "../../requirements/"+name+".yaml")
		}

		page.Data["x-afakt-relations"] = map[string]any{relation: declared}

		var want []string

		for _, name := range linked {
			target := "../../requirements/" + name + ".yaml#criteria"
			link := domain.Link{Target: target, At: domain.Span{Start: 1, End: 2}}
			page.Links = append(page.Links, link)

			if kind == architectureType && slices.Contains(requirements, name) &&
				!slices.Contains(named, name) && !slices.Contains(want, target) {
				want = append(want, target)
			}
		}

		got := make([]string, 0, len(linked))
		for _, problem := range corpusProblems(t, "relation.undeclared", page, corpus) {
			got = append(got, problem.Got)
		}

		if !slices.Equal(got, want) {
			run.Fatalf("got %q, want %q", got, want)
		}
	})
}
