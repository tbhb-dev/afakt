// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package docs

frontmatter: {
	type!:        string & !=""
	title!:       string & =~"\\S"
	description!: string & =~"\\S"
	status!:      string
}
outline: {
	preamble!: [...string]
	headings!: [...{
		level!:  int & >=1 & <=6
		title!:  string
		blocks!: [...string]
	}]
}
