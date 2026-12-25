// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Shared CUE schema for arc42 documentation pages.
package docs

#Arc42Page: {
	title:        string & =~"\\S"
	section?:     int & >=1 & <=12
	body:         string & =~"\\S"
	frontmatter?: {...}
}
