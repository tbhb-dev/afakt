// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The objects of the web UI. The method is Object-Oriented UX (OOUX). Each object, relationship, call to action and
// attribute has a record of its own.
package docs

// The term or system that says what an object is, from the folder of a record.
#Definition: =~"^\\.\\./(content/docs/knowledge/terms|systems)/[a-z0-9-]+\\.(md|yaml)$"

// Where an answer of the API has something.
#From: {
	route!:  =~"^GET /api/v1/[a-z0-9{}/_-]+$"
	fields!: [#Field, ...#Field]
}

// A field of an answer. The health answer has the names of its checks, and one of them has a `_`.
#Field: =~"^[a-z][A-Za-z0-9]*$" | "model_socket"

// One value of an attribute, as a screen says it.
#Value: {
	words!:          #OneLine
	means?:          #Prose
	"needs-person"?: "yes" | "no" | "only-with-a-reason"
	help?:           =~"^\\.\\./content/docs/[a-z0-9./-]+\\.md(#[a-z0-9-]+)?$"
}

#Object: {
	#Record...
	type!:                             "Object"
	title!:                            #OneLine
	"x-afakt-object-status"!:        #Approval
	"x-afakt-object"!: {
		"defined-in"!:  [#Definition, ...#Definition]
		"never-shown"?: [#OneLine]: #Prose // What no screen shows, and why.
	}
}

#Relationship: {
	#Record...
	type!:  "Relationship"
	title!: #OneLine // What a screen calls it.
	"x-afakt-relationship-status"~(status)!: #Approval
	"x-afakt-relations"!:  #Relations & {#type: "Relationship", #retired: status == "retired"} & {"part-of"!: _} // Its object.
	"x-afakt-relationship"!: {
		to!:    #Definition
		count!: "one" | "many"
		says?:  #Prose
		from?:  #From
	}
}

#CallToAction: {
	#Record...
	type!:  "Call to Action"
	title!: #OneLine // What a screen calls it.
	"x-afakt-call-to-action-status"~(status)!: #Approval
	"x-afakt-relations"!:  #Relations & {#type: "Call to Action", #retired: status == "retired"} & {"part-of"!: _} // Its object.
	"x-afakt-call-to-action"!: {
		who!:     "anyone" | "operator" | "creator" | "operator-or-creator"
		says?:    #Prose
		command?: =~"^afakt [a-z][a-z -]*[a-z]$" // Only a command that exists.
	}
}

#Attribute: {
	#Record...
	type!:  "Attribute"
	title!: #OneLine // What a screen calls it.
	"x-afakt-attribute-status"~(status)!: #Approval
	"x-afakt-relations"!:  #Relations & {#type: "Attribute", #retired: status == "retired"} & {"part-of"!: _} // Its object.
	"x-afakt-attribute"!: {
		kind!:   "core" | "metadata" // Core content is the object itself. Metadata is what a list can sort or filter by.
		from!:   #From | #OneLine // A sentence when no answer of the API has it.
		values?: [string]: #Value
	}
}

records: {
	objects:           #Object
	relationships:     #Relationship
	"calls-to-action": #CallToAction
	attributes:        #Attribute
}
