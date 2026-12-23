// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package docs

import (
	"list"
	"strings"
	"time"
)

// One closed list. Add an area here in the same change as its first term.
#TermArea: "agents" | "connections" | "credentials" | "deployment" | "events" | "gateways" | "health" | "images" | "network-policy" | "programs" | "sessions" | "workloads"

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
	sidebar?:       #PageSidebar
	type!:          "Term"
	title!:         #TermName
	description!:   #TermSentence
	superseded_by?: #TermPath
	tags!:          [#TermArea, ...#TermArea] & list.UniqueItems()
	updated!:       #Date
	generated?:     {by!: #TermWriter, at!: #TermInstant}
	sources?:       [#TermSource, ...#TermSource]

	"x-afakt-id"!:            #Id
	"x-afakt-term-status"!:   #TermState
	"x-afakt-synonyms"?:      [#TermSynonym, ...#TermSynonym]
	"x-afakt-distinct-from"?: [#TermPath, ...#TermPath] & list.UniqueItems()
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
	sidebar?:                    #PageSidebar
	type!:                        "Term Alias"
	title!:                       #TermName
	description!:                 #TermSentence
	superseded_by?:               #TermPath
	updated!:                     #Date
	generated?:                   {by!: #TermWriter, at!: #TermInstant}
	"x-afakt-id"!:                #Id
	"x-afakt-term-alias-status"!: #TermState
	"x-afakt-alias-kind"!:        "initialism" | "acronym" | "former-name"
	"x-afakt-alias-of"!:          #TermPath
}

if frontmatter.type == "Term" {
	frontmatter: #TermFrontmatter
	if frontmatter."x-afakt-term-status" != "retired" {
		frontmatter: superseded_by?: error("superseded_by applies only to a retired term")
	}
	outline: headings: [...{level: >=2}]
}

if frontmatter.type == "Term Alias" {
	frontmatter: #TermAliasFrontmatter
	if frontmatter."x-afakt-alias-kind" == "former-name" {
		frontmatter: {
			"x-afakt-term-alias-status": "retired"
			superseded_by!:              frontmatter."x-afakt-alias-of"
		}
	}
	if frontmatter."x-afakt-alias-kind" != "former-name" {
		frontmatter: {
			superseded_by?: error("only a former-name alias has superseded_by")
		}
	}
	outline: {
		preamble: ["paragraph"]
		headings: []
	}
}
