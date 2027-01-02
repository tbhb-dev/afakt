// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package docs

#Example: {
	type!:                     "Example"
	name!:                     string
	"x-afakt-example-status"?: "wip"
	length?:                   int & len(name) @rule("fault.wrong-criticality") // Any rule does.
}

records: example: #Example
