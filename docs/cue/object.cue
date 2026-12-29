// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The objects of the web UI. The method is Object-Oriented UX (OOUX).
package docs

// The term or system that says what an object is, from docs/src/objects.
#Definition: =~"^\\.\\./(content/docs/knowledge/terms|systems)/[a-z0-9-]+\\.(md|yaml)$"

// Where an answer of the API has something.
#From: {
	route!:  =~"^GET /api/v1/[a-z0-9{}/_-]+$"
	fields!: [=~"^[a-z][a-z0-9_]*$", ...=~"^[a-z][a-z0-9_]*$"]
}

#Relationship: {
	to!:    #Definition
	count!: "one" | "many"
	says?:  #Prose
	from?:  #From
}

#Action: {
	who!:     "anyone" | "operator"
	says?:    #Prose
	command?: =~"^afakt [a-z][a-z -]*[a-z]$" // Only a command that exists.
}

// One value of an attribute, as a screen says it.
#Value: {
	words!:          #OneLine
	means?:          #Prose
	"needs-person"?: "yes" | "no" | "only-with-a-reason"
	help?:           =~"^\\.\\./content/docs/[a-z0-9./-]+\\.md(#[a-z0-9-]+)?$"
}

#Attribute: {
	kind!:   "core" | "metadata" // Core content is the object itself. Metadata is what a list can sort or filter by.
	from!:   #From | #OneLine // A sentence when no answer of the API has it.
	values?: [string]: #Value
}

#Object: {
	#Record...
	type!:                             "Object"
	title!:                            #OneLine
	"x-afakt-object-status"!:        #Approval
	"x-afakt-object"!: {
		"defined-in"!:        [#Definition, ...#Definition]
		relationships!:       [#OneLine]: #Relationship // {} says that it has none.
		"calls-to-action"!:   [#OneLine]: #Action // {} says that a person can do nothing with it.
		attributes!:          [#OneLine]: #Attribute
		"never-shown"?:       [#OneLine]: #Prose // What no screen shows, and why.
	}
}

records: objects: #Object
