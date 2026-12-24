// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package docs

pages: "Standard": {
	frontmatter: #StandardFrontmatter

	// standards-001 applies to sections, leaving subheadings to the author.
	outline: sections: #StandardPage.headings
	if frontmatter.title != _|_ {
		outline: {
			sections: [for h in outline.headings if h.level == 2 {h.title}]
			for h in outline.headings if h.level == 2 && h.title == "Rules" {
				rulesBlocks: h.blocks & ["table", ...string]
			}
		}
	}
}
