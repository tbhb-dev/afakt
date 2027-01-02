// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package docs

// The page of one screen. It names the parts of each object that the screen shows.
pages: "Experience": basePage & {
	frontmatter: {status!: string, title!: string}
	outline: {
		sections: ["What to notice", "Objects", "Relationships", "Calls to action", "Attributes", "How old the answer may be", "States of the screen"]
		if frontmatter.title != _|_ {
			headings: [{level: 1, title: frontmatter.title, blocks: [_, ...]}, ...{level: >=2}]
			sections: [for h in headings if h.level == 2 {h.title}]
		}
	}
}
