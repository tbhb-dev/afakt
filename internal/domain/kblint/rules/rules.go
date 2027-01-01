// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package rules provides the knowledge base's built-in checks.
package rules

import (
	"fmt"
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

const (
	docsRoot     = "docs/src/content/docs/"
	idKey        = "x-afakt-id"
	relationsKey = "x-afakt-relations"
)

// All returns the built-in error rules.
//
//nolint:exhaustruct_v5 // Unset Missing keeps these findings at error level.
func All() []kblint.Rule {
	return append(append(schemaRules(), codeRules()...), []kblint.Rule{
		{
			Name: "page.unreadable", Level: kblint.Error,
			Summary: "A page cannot be read.",
			Why:     "Its metadata and content cannot be checked.",
			Fix:     "Make the page readable and correct its format.",
			Check:   kblint.PageCheck(func(*kb.Page, kblint.Emit) {}),
		},
		{
			Name: "id.duplicate", Level: kblint.Error,
			Summary: "A permanent ID identifies multiple pages.",
			Why:     "References by ID need an unambiguous destination.",
			Fix:     "Assign a distinct ID to the newer page.",
			Check:   kblint.CorpusCheck(checkID),
		},
		{
			Name: "link.broken", Level: kblint.Error,
			Summary: "A page link has no destination.",
			Why:     "Readers cannot reach the referenced document.",
			Fix:     "Point the link to an existing page.",
			Check:   kblint.CorpusCheck(checkLinks),
		},
		{
			Name: "path.missing", Level: kblint.Error, Gone: true,
			Summary: "A page names code that isn't there.",
			Why:     "The code no longer leads to the page.",
			Fix:     "Name the code's new path, or remove the entry.",
			Check:   kblint.CorpusCheck(checkPaths),
		},
		{
			Name: "relation.loop", Level: kblint.Error,
			Summary: "A page replaces itself through superseded-by.",
			Why:     "A reader who follows the replacements never reaches a current page.",
			Fix:     "Point superseded-by to the page that is current.",
			Check:   kblint.CorpusCheck(checkLoop),
		},
		{
			Name: "relation.broken", Level: kblint.Error,
			Summary: "A relation points to an absent document.",
			Why:     "Traversal of the knowledge base depends on valid targets.",
			Fix:     "Update the relation to an existing document.",
			Check:   kblint.CorpusCheck(checkRelations),
		},
		{
			Name: "relation.undeclared", Level: kblint.Error, Gone: false,
			Summary: "An Architecture page links a requirement that no relation names.",
			Why:     "Context assembly follows only relations, so it leaves the requirement out.",
			Fix:     "Add the requirement to describes under x-afakt-relations.",
			Check:   kblint.CorpusCheck(checkDeclared),
		},
		{
			Name: "rule.invalid-citation", Level: kblint.Error, Missing: false,
			Summary: "A citation names a retired or unknown rule.",
			Why:     "Readers need to find the rules that apply.",
			Fix:     "Cite a current rule or remove the reference.",
			Check:   kblint.CorpusCheck(checkCitations),
		},
	}...)
}

//nolint:exhaustruct_v5 // Evidence includes the applicable fields.
func checkID(page *kb.Page, corpus *kb.Corpus, emit kblint.Emit) {
	identifier := page.ID()
	if identifier == "" {
		return
	}

	for _, peer := range corpus.WithID(identifier) {
		if peer.Path >= page.Path {
			continue
		}

		emit(kblint.Problem{
			At:      page.Place(idKey),
			Key:     idKey,
			Got:     identifier,
			Message: "ID also declared in " + peer.Path + ".",
			Related: []kblint.Related{
				{Page: peer.Path, At: peer.Place(idKey), Note: "Duplicate declaration"},
			},
		})
	}
}

// CommonMark permits a backslash before any ASCII punctuation character.
var markdownEscape = regexp.MustCompile("\\\\([!-/:-@\\[-`{-~])")

//nolint:exhaustruct_v5 // Link evidence needs only a destination and location.
func checkLinks(page *kb.Page, corpus *kb.Corpus, emit kblint.Emit) {
	for _, link := range page.Links {
		file := linkPath(link.Target)
		if file == "" {
			continue
		}

		if strings.HasPrefix(file, "/") {
			if path.Ext(file) == "" && !siteExists(corpus, file) {
				emit(
					kblint.Problem{
						At:      link.At,
						Got:     link.Target,
						Message: "No site page matches " + file + ".",
					},
				)
			}

			continue
		}

		target := path.Join(path.Dir(page.Path), file)
		if (strings.HasPrefix(target, docsRoot) && pageExtension(target) || kb.IsRecord(target)) &&
			corpus.At(target) == nil {
			emit(missing(target, link.Target, "", link.At))
		}
	}
}

// linkPath decodes a local URL, discarding its query and fragment.
func linkPath(raw string) string {
	destination, _, _ := strings.Cut(markdownEscape.ReplaceAllString(raw, "$1"), "#")

	parsed, err := url.Parse(destination)
	if err != nil || parsed.Scheme != "" || strings.HasPrefix(destination, "//") {
		return ""
	}

	return parsed.Path
}

func pageExtension(file string) bool {
	switch path.Ext(file) {
	case ".md", ".mdx", ".yaml":
		return true
	default:
		return false
	}
}

func siteExists(corpus *kb.Corpus, file string) bool {
	route := strings.Trim(path.Clean(file), "/")

	for _, entry := range corpus.SitePages {
		if astroMatches(entry, route) {
			return true
		}
	}

	for _, page := range corpus.Pages {
		entry, withinDocs := strings.CutPrefix(page.Path, docsRoot)
		if !withinDocs || (path.Ext(entry) != ".md" && path.Ext(entry) != ".mdx") {
			continue
		}

		slug, hasSlug := page.Data["slug"].(string)
		if !hasSlug {
			stem := "/" + strings.TrimSuffix(entry, path.Ext(entry))
			slug = strings.TrimPrefix(strings.TrimSuffix(stem, "/index"), "/")
		}

		if slug == route {
			return true
		}
	}

	return false
}

func astroMatches(entry, route string) bool {
	stem := strings.TrimSuffix(entry, ".astro")
	switch {
	case path.Base(stem) == "index":
		return strings.Trim(strings.TrimSuffix("/"+stem, "/index"), "/") == route
	case strings.Contains(path.Base(stem), "["):
		dir := path.Dir(stem)
		// A rest parameter such as [...id] also matches the folder itself.
		if strings.HasPrefix(path.Base(stem), "[...") && route == strings.TrimPrefix(dir, ".") {
			return true
		}

		return route != "" && (dir == "." || strings.HasPrefix(route, dir+"/"))
	default:
		return stem == route
	}
}

// Match the target forms declared in docs/cue/common.cue.
var relationTarget = regexp.MustCompile(`^(?:[^/\s#:][^\s#:]*\.(?:mdx?|yaml)|\.|\.\.(?:/\.\.)*)$`)

func checkRelations(page *kb.Page, corpus *kb.Corpus, emit kblint.Emit) {
	relations, _ := page.Data[relationsKey].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(relations)) {
		list, _ := relations[name].([]any)
		for index, value := range list {
			target, _ := value.(string)
			if !relationTarget.MatchString(target) {
				continue
			}

			resolved := page.Target(target)
			if corpus.At(resolved) == nil {
				key := fmt.Sprintf("%s.%s[%d]", relationsKey, name, index)
				emit(missing(resolved, target, key, page.Place(key)))
			}
		}
	}
}

func checkPaths(page *kb.Page, corpus *kb.Corpus, emit kblint.Emit) {
	for index, name := range page.Paths() {
		checkPath(page, corpus, fmt.Sprintf("x-afakt-paths[%d]", index), name, emit)
	}

	for index, name := range page.CodeFiles() {
		checkPath(page, corpus, fmt.Sprintf("x-afakt-code[%d].file", index), name, emit)
	}
}

func checkPath(page *kb.Page, corpus *kb.Corpus, key, name string, emit kblint.Emit) {
	if !corpus.HasFile(name) {
		emit(fieldProblem(page, key, name, "No code at "+name+"."))
	}
}

// checkLoop follows the replacements of a page, and of each page that replaces
// it, until one leads back or there's no new one.
func checkLoop(page *kb.Page, corpus *kb.Corpus, emit kblint.Emit) {
	const relation = "superseded-by"

	next := page.Relations()[relation]
	seen := make(map[string]bool)

	for len(next) > 0 {
		name := next[0]
		next = next[1:]

		if name == page.Path {
			key, message := relationsKey+"."+relation, "The replacements lead back to "+name+"."
			emit(fieldProblem(page, key, "", message))

			return
		}

		if replacement := corpus.At(name); replacement != nil && !seen[name] {
			seen[name] = true

			next = append(next, replacement.Relations()[relation]...)
		}
	}
}

func fieldProblem(page *kb.Page, key, got, message string) kblint.Problem {
	return kblint.Problem{
		Page: "", At: page.Place(key), Key: key, Got: got, Message: message,
		Allowed: nil, Related: nil,
	}
}

//nolint:exhaustruct_v5 // A missing document has no source location.
func missing(target, got, key string, at kb.Span) kblint.Problem {
	return kblint.Problem{
		At: at, Key: key, Got: got, Message: "Missing document " + target + ".",
		Related: []kblint.Related{{Page: target, Note: "Target path"}},
	}
}
