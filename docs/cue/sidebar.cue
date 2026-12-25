// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package docs

#SidebarFolder: {
	label?:   #OneLine
	order?:   number
	flatten?: bool
	hidden?:  bool
	link?:    bool // One link to the folder's own address, for pages that the site makes from data.
	// More links right below it, by the last part of each address.
	pages?: [#Slug]: #OneLine
	if pages != _|_ {
		link!: true
	}
}
