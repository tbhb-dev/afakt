// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package lint

import (
	"fmt"
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
)

const (
	docsRoot     = "docs/src/content/docs/"
	idKey        = "x-afakt-id"
	relationsKey = "x-afakt-relations"
)

// All returns the built-in error rules.
//
//nolint:exhaustruct_v5 // Unset Missing keeps these findings at error level.
func All() []Rule {
	return append(schemaRules(), []Rule{
		{
			Name: "page.unreadable", Level: Error,
			Summary: "A page cannot be read.",
			Why:     "Its metadata and content cannot be checked.",
			Fix:     "Make the page readable and correct its format.",
			Check:   PageCheck(func(*domain.Page, Emit) {}),
		},
		{
			Name: "id.duplicate", Level: Error,
			Summary: "A permanent ID identifies multiple pages.",
			Why:     "References by ID need an unambiguous destination.",
			Fix:     "Assign a distinct ID to the newer page.",
			Check:   CorpusCheck(checkID),
		},
		{
			Name: "link.broken", Level: Error,
			Summary: "A page link has no destination.",
			Why:     "Readers cannot reach the referenced document.",
			Fix:     "Point the link to an existing page.",
			Check:   CorpusCheck(checkLinks),
		},
		{
			Name: "path.missing", Level: Error,
			Summary: "A page names code that isn't there.",
			Why:     "The code no longer leads to the page.",
			Fix:     "Name the code's new path, or remove the entry.",
			Check:   CorpusCheck(checkPaths),
		},
		{
			Name: "relation.loop", Level: Error,
			Summary: "A page replaces itself through superseded-by.",
			Why:     "A reader who follows the replacements never reaches a current page.",
			Fix:     "Point superseded-by to the page that is current.",
			Check:   CorpusCheck(checkLoop),
		},
		{
			Name: "relation.broken", Level: Error,
			Summary: "A relation points to an absent document.",
			Why:     "Traversal of the knowledge base depends on valid targets.",
			Fix:     "Update the relation to an existing document.",
			Check:   CorpusCheck(checkRelations),
		},
		{
			Name: "relation.undeclared", Level: Error,
			Summary: "An Architecture page links a requirement that no relation names.",
			Why:     "Context assembly follows only relations, so it leaves the requirement out.",
			Fix:     "Add the requirement to describes under x-afakt-relations.",
			Check:   CorpusCheck(checkDeclared),
		},
		{
			Name: "rule.invalid-citation", Level: Error, Missing: false,
			Summary: "A citation names a retired or unknown rule.",
			Why:     "Readers need to find the rules that apply.",
			Fix:     "Cite a current rule or remove the reference.",
			Check:   CorpusCheck(checkCitations),
		},
	}...)
}

//nolint:exhaustruct_v5 // Evidence includes the applicable fields.
func checkID(page *domain.Page, corpus *domain.Corpus, emit Emit) {
	identifier := page.ID()
	if identifier == "" {
		return
	}

	for _, peer := range corpus.WithID(identifier) {
		if peer.Path >= page.Path {
			continue
		}

		emit(Problem{
			At:      page.Place(idKey),
			Key:     idKey,
			Got:     identifier,
			Message: "ID also declared in " + peer.Path + ".",
			Related: []Related{
				{Page: peer.Path, At: peer.Place(idKey), Note: "Duplicate declaration"},
			},
		})
	}
}

// CommonMark permits a backslash before any ASCII punctuation character.
var markdownEscape = regexp.MustCompile("\\\\([!-/:-@\\[-`{-~])")

//nolint:exhaustruct_v5 // Link evidence needs only a destination and location.
func checkLinks(page *domain.Page, corpus *domain.Corpus, emit Emit) {
	for _, link := range page.Links {
		file := linkPath(link.Target)
		if file == "" {
			continue
		}

		if strings.HasPrefix(file, "/") {
			if path.Ext(file) == "" && !siteExists(corpus, file) {
				emit(
					Problem{
						At:      link.At,
						Got:     link.Target,
						Message: "No site page matches " + file + ".",
					},
				)
			}

			continue
		}

		target := path.Join(path.Dir(page.Path), file)
		if (strings.HasPrefix(target, docsRoot) && pageExtension(target) || domain.IsRecord(target)) &&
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

func siteExists(corpus *domain.Corpus, file string) bool {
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

func checkRelations(page *domain.Page, corpus *domain.Corpus, emit Emit) {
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

func checkPaths(page *domain.Page, corpus *domain.Corpus, emit Emit) {
	for index, name := range page.Paths() {
		checkPath(page, corpus, fmt.Sprintf("x-afakt-paths[%d]", index), name, emit)
	}

	for index, name := range page.CodeFiles() {
		checkPath(page, corpus, fmt.Sprintf("x-afakt-code[%d].file", index), name, emit)
	}
}

func checkPath(page *domain.Page, corpus *domain.Corpus, key, name string, emit Emit) {
	if !corpus.HasFile(name) {
		emit(fieldProblem(page, key, name, "No code at "+name+"."))
	}
}

// checkLoop follows the replacements of a page, and of each page that replaces
// it, until one leads back or there's no new one.
func checkLoop(page *domain.Page, corpus *domain.Corpus, emit Emit) {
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

func fieldProblem(page *domain.Page, key, got, message string) Problem {
	return Problem{
		Page: "", At: page.Place(key), Key: key, Got: got, Message: message,
		Allowed: nil, Related: nil,
	}
}

//nolint:exhaustruct_v5 // A missing document has no source location.
func missing(target, got, key string, at domain.Span) Problem {
	return Problem{
		At: at, Key: key, Got: got, Message: "Missing document " + target + ".",
		Related: []Related{{Page: target, Note: "Target path"}},
	}
}
