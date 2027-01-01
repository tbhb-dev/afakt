// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kbquery

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
)

// Step records how an item entered the context.
type Step struct {
	From string `json:"from"` // A starting point, the code below one that a page names, or a page's path.
	By   string `json:"by"`   // A field or the relation between the two pages.
	Back bool   `json:"back"` // The page itself has the relation, and From is its target.
	page *domain.Page
}

// Item is a page or record with its reason for inclusion.
type Item struct {
	Result

	Lines  []domain.Line `json:"lines,omitempty"` // What a binding item asks for and why.
	Number string        `json:"number,omitempty"`
	Step   Step          `json:"step"`
}

// Context lists what a set of starting points needs from a knowledge base.
type Context struct {
	Commit  string   `json:"commit"`
	Binding []Item   `json:"binding"`
	Index   []Item   `json:"index"`
	Gaps    []string `json:"gaps"`
}

// Assemble follows relations from files, folders, page paths, and permanent IDs.
// The snapshot supplies the corpus in path order.
func Assemble(corpus *domain.Corpus, texts map[string][]domain.Piece, start []string) Context {
	answer := Context{Commit: "", Binding: []Item{}, Index: []Item{}, Gaps: []string{}}
	links := contextLinks(corpus, &answer.Gaps)
	seen := make(map[string]bool)

	var found []Step

	add := func(step Step, eligible bool) {
		if seen[step.page.Path] {
			return
		}

		seen[step.page.Path] = true
		found = append(found, step)

		item := Item{
			Result: result(step.page, texts[step.page.Type()]), Lines: nil, Number: "", Step: step,
		}
		if eligible && binds(step.page) {
			item.Lines = step.page.Lines()
			item.Number = fmt.Sprintf("K%d", len(answer.Binding)+1)
			answer.Binding = append(answer.Binding, item)
		} else {
			answer.Index = append(answer.Index, item)
		}
	}

	for _, name := range slices.Compact(slices.Sorted(slices.Values(start))) {
		if name != "" {
			addStarts(name, corpus.Pages, add, &answer.Gaps)
		}
	}

	seeds := len(found)

	for index := 0; index < len(found); {
		follow(links[found[index].page.Path], false, add)
		index++
	}

	// The range keeps its original length while it adds neighbors to found.
	for index, step := range found {
		if index < seeds || binds(step.page) {
			follow(links[step.page.Path], true, add)
		}
	}

	return answer
}

func follow(links []Step, all bool, add func(Step, bool)) {
	for _, step := range links {
		if all || !step.Back && (step.By == "describes" || step.By == "superseded-by") {
			add(step, !all)
		}
	}
}

func addStarts(name string, pages []*domain.Page, add func(Step, bool), gaps *[]string) {
	matched, covered := false, false
	below := strings.TrimPrefix(strings.TrimSuffix(name, "/")+"/", "./") // The root is ".".

	for _, page := range pages {
		from, key := startAt(name, below, page)

		if key != "" && page.Unreadable == "" {
			matched, covered = true, page.Type() != "Rules" || covered
			add(Step{From: from, By: key, Back: false, page: page}, true)
		}
	}

	switch {
	case !matched:
		*gaps = append(*gaps, name+" has no matching page or record.")
	case !covered:
		*gaps = append(*gaps, name+" is covered only by rules.")
	}
}

// startAt says where a page starts from a name, and why. The key is empty if it
// doesn't. below is the name as the folder that has what's inside it.
func startAt(name, below string, page *domain.Page) (string, string) {
	from := name

	key, entry := page.CodeKey(name)
	if entry != "" && strings.HasPrefix(entry, below) {
		from = entry
	}

	switch {
	case name == page.ID():
		key = "x-afakt-id"
	case name == page.Path, key == "" && strings.HasPrefix(page.Path, below):
		key = "path"
	}

	return from, key
}

func binds(page *domain.Page) bool {
	types := []string{"Requirement", "Constraint", "Security Control", "Rules"}

	return slices.Contains(types, page.Type()) && page.Status() != "retired" &&
		page.Status() != "deprecated"
}

func contextLinks(corpus *domain.Corpus, gaps *[]string) map[string][]Step {
	links := make(map[string][]Step)

	for _, page := range corpus.Pages {
		if page.Unreadable != "" {
			*gaps = append(*gaps, page.Path+" could not be read.")

			continue
		}

		relations := page.Relations()
		for _, name := range slices.Sorted(maps.Keys(relations)) {
			for _, target := range relations[name] {
				connect(corpus, links, Step{From: target, By: name, Back: true, page: page}, gaps)
			}
		}
	}

	return links
}

func connect(corpus *domain.Corpus, links map[string][]Step, back Step, gaps *[]string) {
	if strings.HasPrefix(back.From, "https://") {
		return
	}

	switch target := corpus.At(back.From); {
	case target == nil && !corpus.HasFile(back.From):
		*gaps = append(*gaps, back.From+" is missing.")
	case target == nil:
		*gaps = append(*gaps, back.From+" has no knowledge base page.")
	case target.Unreadable == "":
		forward := Step{From: back.page.Path, By: back.By, Back: false, page: target}
		links[back.page.Path] = append(links[back.page.Path], forward)
		links[back.From] = append(links[back.From], back)
	}
}
