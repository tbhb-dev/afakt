// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package docs

import (
	"list"
	"strings"
	"time"
)

// One closed list. Add an area here in the same change as its first term.
#TermArea: "agents" | "connections" | "credentials" | "deployment" | "events" | "gateways" | "health" | "images" | "network-policy" | "programs" | "sessions" | "work" | "workflows" | "workloads"

// Text that shows as written: no Markdown characters and no line breaks.
// An underscore inside a name such as AFAKT_EVENTS is fine. At the edge of a word it's emphasis.
#TermText:  =~"^\\S(.*\\S)?$" & !~"[`*<>\\[\\]\\r\\n]" & !~"(^|[^0-9A-Za-z_])_|_([^0-9A-Za-z_]|$)"
#TermState: "draft" | "approved" | "retired"

#TermName: #TermText & strings.MaxRunes(80)
#TermPath: =~"^[a-z0-9]+(-[a-z0-9]+)*\\.md$"

#TermInstant: time.Format("2006-01-02T15:04:05Z")

// One plain-text sentence: it ends in a period, and no other sentence starts in it.
#TermSentence: #TermText & =~"\\.$" & !~"[.!?][\"”’)]*\\s+\\S" & strings.MaxRunes(300)

// A person, a program, or an agent as its harness and model.
#TermWriter: =~"^((human|process):[a-z0-9][a-z0-9._-]*|[a-z0-9][a-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*)$"

#TermFrontmatter: {
	sidebar?:     #PageSidebar
	type!:        "Term"
	title!:       #TermName
	description!: #TermSentence
	tags!:        [#TermArea, ...#TermArea] & list.UniqueItems()
	updated?:     #Date
	generated?:   {by!: #TermWriter, at!: #TermInstant}
	sources?:     [#TermSource, ...#TermSource]

	"x-afakt-id"!:              #Id
	"x-afakt-term-status"~(S)!: #TermState
	// Ordinary English too: the site never marks this term's names, only a link to its page.
	// Set it when more than about one use in ten means something else.
	"x-afakt-everyday-word"?: bool
	"x-afakt-synonyms"?:        [#TermSynonym, ...#TermSynonym]
	"x-afakt-relations"?: #Relations & {#type: "Term", #retired: S == "retired"} & {
		"distinct-from"?: [...#TermPath]
		"superseded-by"?: [...#TermPath]
	}
}

#TermSource: {
	resource!: =~"^https://[^\\s/]+\\S*$"
	title!:    #TermText
}

#TermSynonym: {
	label!:  #TermName
	status!: "admitted" | "deprecated"
	note?:   #TermText
}

#TermAliasFrontmatter: {
	sidebar?:                         #PageSidebar
	type!:                            "Term Alias"
	title!:                           #TermName
	description!:                     #TermSentence
	updated?:                         #Date
	generated?:                       {by!: #TermWriter, at!: #TermInstant}
	"x-afakt-id"!:                    #Id
	"x-afakt-term-alias-status"~(S)!: #TermState
	"x-afakt-alias-kind"!:            "initialism" | "acronym" | "former-name"
	"x-afakt-relations"!: #Relations & {#type: "Term Alias", #retired: S == "retired"} & {
		"alias-of"!:      [#TermPath]
		"superseded-by"?: [...#TermPath]
	}
}

pages: "Term": {
	frontmatter: #TermFrontmatter
	outline: headings: [...{level: >=2}]
}

pages: "Term Alias": {
	frontmatter: #TermAliasFrontmatter
	if frontmatter.title != _|_ {
		if frontmatter."x-afakt-alias-kind" == "former-name" {
			frontmatter: "x-afakt-term-alias-status"!: "retired"
		}
	}
	outline: {
		preamble: ["paragraph"]
		headings: []
	}
}
