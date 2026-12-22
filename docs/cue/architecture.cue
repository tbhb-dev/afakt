// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// An Architecture page says how a part of afakt works on main today. The planned design has a type of its own.
package docs

#Architecture: {
	#Common...
	type:                          "Architecture"
	"x-afakt-architecture-status"!: #Approval
}

if frontmatter.type == "Architecture" {frontmatter: #Architecture}
