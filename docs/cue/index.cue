// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package docs

import "list"

pages: "Index": {
	frontmatter: {
		type: "Index"
		sidebar!: label!: "Overview"
		status: "draft" | "stable" | "deprecated"
	}
	// Short indexes can put all navigation before the first heading.
	outline: {
		_blocks:        list.Concat([outline.preamble, for h in outline.headings {h.blocks}])
		hasListOrTable: true & (list.Contains(_blocks, "list") || list.Contains(_blocks, "table"))
	}
}
