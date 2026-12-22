// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package docs

frontmatter: {
	type!:        string & !=""
	title!:       string & =~"\\S"
	description!: string & =~"\\S"
}

// A term has a status key of its own. term.cue checks it.
if frontmatter.type != "Term" && frontmatter.type != "Term Alias" {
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
