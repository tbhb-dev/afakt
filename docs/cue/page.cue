// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package docs

basePage: {
	frontmatter: {
		sidebar?:     #PageSidebar
		type!:        string & !=""
		title!:       string & =~"\\S"
		description!: string & =~"\\S"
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
pages: [string]: basePage
