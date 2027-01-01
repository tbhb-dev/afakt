// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The frontmatter every document in the knowledge base carries.
// A type embeds #Common, then adds its own status key, x-afakt-<type>-status, and any other keys it needs.
package docs

import (
	"list"
	"time"
)

#Instant: string & time.Format("2006-01-02T15:04:05Z")

#Path: =~"^[^/\\s#:][^\\s#:]*\\.(mdx?|yaml)$"

// In a relation, a path of only dots is short for the index.md in that folder: "." or "..".
#Folder: =~"^(\\.|\\.\\.(/\\.\\.)*)$"
#URL:    =~"^https://[^\\s/]+\\S*$"
#Target: #Path | #Folder

// Who did something. The last form is OKF's own for an agent, used until an agent has an ID.
#Human:   =~"^human:[a-z0-9][a-z0-9._-]*$"
#Process: =~"^process:[a-z0-9][a-z0-9._/-]*$"
#Agent:   =~"^agent:[a-z0-9][a-z0-9_]*$" | =~"^(claude-code|codex|antigravity)/[A-Za-z0-9][A-Za-z0-9._-]*$"
#Actor:   #Human | #Process | #Agent

#Contributor: {
	role!:    "generated" | "assisted"
	harness!: =~"^(claude-code|codex|antigravity)(:[0-9A-Za-z][0-9A-Za-z._+-]*)?$" | "unknown"
	model!:   =~"^(anthropic|openai|gcp\\.gemini):[0-9A-Za-z][0-9A-Za-z._-]*$" | "unknown"
	at!:      #Instant | "unknown"
	effort?:  =~"^[a-z0-9][a-z0-9._-]*$"

	// From afakt's launch record. An agent that has an ID has all three.
	agent?:  =~"^agent_[0-7][0-9a-hjkmnp-tv-z]{25}$"
	launch?: =~"^agent_launch_[0-7][0-9a-hjkmnp-tv-z]{25}$"
	for?:    #OneLine
	if agent != _|_ {launch!: _, for!: _}

	// Written before afakt kept launch records. New text doesn't use these.
	surface?:  =~"^[^\\s;,]+$"
	session?:  =~"^sha-256-64:[0-9a-f]{16}$"
	subagent?: =~"^sha-256-64:[0-9a-f]{16}$"
}

#Generated: {
	by!:                     #Actor
	at!:                     #Instant
	"x-afakt-contributors"?: [#Contributor, ...#Contributor]
}

#Source: {
	id?:            =~"^[a-z0-9][a-z0-9._-]*$"
	resource!:      =~"^https?://\\S+$" | #Path | =~"^urn:afakt:file:[^\\s@]+@[0-9a-f]{40}$"
	title?:         #OneLine
	author?:        #OneLine
	last_modified?: #Instant
}

#Verified: {
	by!: #Human | #Process
	at!: #Instant
}

// Code that a page is about, from the repository's root: a file, or a folder that ends in a slash.
// No segment is "." or "..".
#Paths: [_, ...] & list.UniqueItems() & [...=~"^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*/?$" & !~"(^|/)\\.{1,2}(/|$)"]

#PageSidebar: {label?: #OneLine, order?: number, hidden?: bool}

#Common: {
	// Required on every document.
	type!:         #OneLine
	title!:        #OneLine
	description!:  #OneLine
	"x-afakt-id"!: #Id
	generated!:    #Generated

	// Optional on every document.
	tags?:                                     [#Slug, ...#Slug] & list.UniqueItems()
	resource?:                                 =~"^https?://\\S+$"
	sources?:                                  [#Source, ...#Source]
	verified?:                                 [#Verified, ...#Verified]
	stale_after?:                              #Instant
	"x-afakt-owner"?:                          =~"^(human|duty):[a-z0-9][a-z0-9._-]*$"
	"x-afakt-generated-from"~(generatedFrom)?: {source!: #OneLine, digest!: =~"^sha256:[0-9a-f]{64}$"}
	sidebar?:                                  #PageSidebar
	bibliography?:                             bool

	// Another producer's keys pass. Any other unknown key is an error.
	{[=~"^x-" & !~"^x-afakt-"]: _}

	// A document generated from another source is written by a process, never by hand.
	if generatedFrom != _|_ {
		generated: by: #Process
	}
}

// Every state name that a status key may use. A new name goes here first, with its meaning.
// rely says whether a reader can act on a page in that state.
states: [string]: {meaning!: #OneLine, rely!: bool}
states: {
	wip:      {meaning: "Not finished. The linter only advises about what's missing.", rely: false}
	draft:    {meaning: "Finished, but nobody has approved it.", rely: false}
	approved: {meaning: "A review accepted it.", rely: true}
	retired:  {meaning: "Don't use it. It was replaced, withdrawn or never accepted.", rely: false}
}
#State: or([for name, _ in states {name}])

// What most types use. A type that needs fewer states, such as Term, lists its own.
#Approval: #State & ("wip" | "draft" | "approved" | "retired")

// An agent that didn't write the page did real work with it, and it worked.
#Validation: {
	by!:       #Agent
	at!:       #Instant
	evidence!: =~"^https://\\S+$" | #Id
}

// Process documentation embeds this. An approved page needs a validation, and an unfinished or unapproved one can't have it.
// A type sets #status to its own status, and #needed to false for a page that belongs to no process.
#Validated: {
	#status:               string
	#needed:               bool | *true
	generated!:            {by!: _}
	"x-afakt-validation"?: #Validation @rule("validation.wrong")
	// Only an ID names one agent. Two runs of the same model have the same name otherwise, so the reviewer checks those.
	if generated.by =~ "^agent:" {"x-afakt-validation"?: {by: !=generated.by | error("the agent that wrote the page can't validate it")}}
	if #status == "approved" && #needed {"x-afakt-validation"!: _}
	if #status == "wip" || #status == "draft" {"x-afakt-validation"?: error("a page that isn't approved yet can't have a validation")}
}

// What every YAML record has. A type embeds this, then adds its own status key, its relations and any other keys it needs.
// OKF's own keys keep their names, and every other key has the prefix, as on a page.
#Record: {
	type!:         #OneLine
	"x-afakt-id"!: #Id
	tags?:         [#Slug, ...#Slug] & list.UniqueItems()
	sources?:      [#Source, ...#Source]
}
