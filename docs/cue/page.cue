// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package docs

frontmatter: {
	sidebar?:     #PageSidebar
	type!:        string & !=""
	title!:       string & =~"\\S"
	description!: string & =~"\\S"
}

// These types have a status key of their own, and their own files check it.
if frontmatter.type !~ "^(Term|Term Alias|Process|Procedure|Rules|RFC|RFC Page|Architecture|Fault)$" {
	frontmatter: status!: string
}
outline: {
	preamble!: [...string]
	headings!: [...{
		level!:  int & >=1 & <=6
		title!:  string
		blocks!: [...string]
	}]
}
