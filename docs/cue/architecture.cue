// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// An Architecture page says how a part of afakt works, or how it will.
// wip: the design has open decisions. draft: the design is settled, but the code may not match it yet.
// approved: a review accepted the page, and it matches the code. retired: the page no longer applies.
package docs

#Architecture: {
	#Common...
	type:                                    "Architecture"
	"x-afakt-relations"?:                    #Relations & {#type: "Architecture", #retired: status == "retired"}
	"x-afakt-architecture-status"~(status)!: #Approval
	"x-afakt-paths"~(paths)?:                #Paths

	// A page about code says which parts, requirements, limits and security records it describes.
	if paths != _|_ {
		"x-afakt-relations"!: describes!: _
	}
}

pages: "Architecture": {frontmatter: #Architecture}
