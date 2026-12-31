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
	group?: bool // Those links go inside a group, after the folder's own link.
	if pages != _|_ {
		link!: true
	}
	if group != _|_ {
		link!: true
	}
}
