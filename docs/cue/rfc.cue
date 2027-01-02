// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// An RFC is a proposal in a numbered folder. Its index page has the metadata, and its other pages name it.
// //docs:rfcs_test checks numbers, folder membership, and size limits.
package docs

import (
	"list"
	"strconv"
	"strings"
)

// What every type of RFC has. Each type adds its own status key.
#Proposal: {
	#Common...
	#kind:                  "RFC" | "Web UI RFC"
	#over:                  bool
	type:                   #kind
	"x-afakt-relations"?:   #Relations & {#type: #kind, #retired: #over}
	"x-afakt-label"!:       =~"^RFC-[0-9]{4}$"
	"x-afakt-rfc-outcome"?: "completed" | "rejected" | "withdrawn"
	if #over {"x-afakt-rfc-outcome"!: _}
	if !#over {"x-afakt-rfc-outcome"?: error("only a retired RFC has an outcome")}
}

#RFC: {
	#Proposal...
	#kind:                     "RFC"
	#status:                   S
	#over:                     S == "retired"
	"x-afakt-rfc-status"~(S)!: #Approval
}

// A proposal for a screen of the web UI, with mockups.
#WebUIRFC: {
	#Proposal...
	#kind:                            "Web UI RFC"
	#status:                          S
	#over:                            S == "retired"
	"x-afakt-web-ui-rfc-status"~(S)!: #Approval
}

#RFCPage: {
	#Common...
	type:                 "RFC Page"
	"x-afakt-relations"!: #Relations & {#type: "RFC Page", #retired: false} & {"part-of"!: [#Folder | =~"^(\\.\\./)*index\\.md$"]}
}

pages: "RFC Page": {frontmatter: #RFCPage}

pages: "RFC": {
	frontmatter: #RFC
	// Web UI RFCs already require these sections at every number and status.
	if strconv.Atoi(strings.TrimPrefix(frontmatter."x-afakt-label", "RFC-")) >= 34 || frontmatter.#status == "wip" || frontmatter.#status == "draft" {
		outline: {
			headings!: _
			_sections: [for h in headings if h.level == 2 {h.title}]
			for s in ["Problem", "Proposal", "Decisions to make"] if !list.Contains(_sections, s) {
				"missing \(s)": error("the page needs the section \"\(s)\"")
			}
		}
	}
}

pages: "Web UI RFC": {
	frontmatter: #WebUIRFC
	outline: {
		headings!: _
		_sections: [for h in headings if h.level == 2 {h.title}]
		// `sections` would refuse a section of the author's own, so this looks for each one.
		for s in ["Summary", "Problem", "Proposal", "Decisions to make", "Parts that the design system lacks"] if !list.Contains(_sections, s) {
			"missing \(s)": error("the page needs the section \"\(s)\"")
		}
	}
}
