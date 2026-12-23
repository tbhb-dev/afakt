// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// An RFC is a proposal in a numbered folder. Its index page has the metadata, and its other pages name it.
// //docs:rfcs_test checks what needs more than one page, such as unique numbers.
package docs

#RFC: {
	#Common...
	#status:                   S
	type:                      "RFC"
	"x-afakt-relations"?:      #Relations & {#type: "RFC", #retired: S == "retired"}
	"x-afakt-label"!:          =~"^RFC-[0-9]{4}$"
	"x-afakt-rfc-status"~(S)!: #Approval
	"x-afakt-rfc-outcome"?:    "completed" | "rejected" | "withdrawn"
	if S == "retired" {"x-afakt-rfc-outcome"!: _}
	if S != "retired" {"x-afakt-rfc-outcome"?: error("only a retired RFC has an outcome")}
}

#RFCPage: {
	#Common...
	type:                 "RFC Page"
	"x-afakt-relations"!: #Relations & {#type: "RFC Page", #retired: false} & {"part-of"!: [#Folder | =~"^(\\.\\./)*index\\.md$"]}
}

if frontmatter.type == "RFC" {frontmatter: #RFC}
if frontmatter.type == "RFC Page" {frontmatter: #RFCPage}
