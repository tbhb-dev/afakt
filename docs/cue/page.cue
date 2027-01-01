// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package docs

basePage: {
	frontmatter: {
		sidebar?:      #PageSidebar
		bibliography?: bool
		type!:         string & !=""
		title!:        string & =~"\\S"
		description!:  string & =~"\\S"
	}
	outline: {
		preamble!: [...string]
		headings!: [...{
			level!:  int & >=1 & <=6
			title!:  string
			blocks!: [...string]
		}]
	}
}

generic: basePage & {frontmatter: {type: !="Rules", status!: string}}

pages: "CLI Reference": basePage & {frontmatter: {status!: string, "x-afakt-paths"?: #Paths}}

// A top-level key of a page or record can name a rule with @rule. A finding has that rule if the value
// is allowed, but isn't the one that follows from the other values.
pages: [string]: basePage
