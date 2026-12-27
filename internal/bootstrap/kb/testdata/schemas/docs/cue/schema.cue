// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package docs

generic: frontmatter: {
	#Common
	status?: string
}
pages: Index: generic
records: {systems: #Record, requirements: #Record}
records: rules: {
	#Record
	"x-afakt-rules-status"?: string
}
relations: "made-of": {}
