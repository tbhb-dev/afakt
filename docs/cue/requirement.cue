// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The types for requirements, constraints, needs and systems, as YAML files.
// OKF's own keys keep their names. Every other field name uses dashes, and starts with x-afakt- at the top level.
package docs

import (
	"list"
	"strings"
)

#Clause: string & !="" & !~"(?i)\\bshall\\b" & !~"[.;]$" & !~"^[ ]|[ ]$" & !~"(?i)^(where|while|when|if|then)\\b"
#Prose:  string & =~"\\.$" & !~"(?i)\\bshall\\b"
#OS:     "macOS" | "Linux" | "Windows"
#Name:   #Clause & !~"(?i)^(the|a|an) "

// The parts of the sentence, in the order that EARS puts them.
#EARS: {
	where?:  #Clause
	while?:  [...#Clause] & list.MinItems(1)
	when?:   #Clause
	if?:     #Clause
	system!: #Name // The title of a System record. records.test.ts checks that it exists.
	shall!:  #Clause

	_event: [if when != _|_ {"when"}, if if != _|_ {"if"}]
	_event: list.MaxItems(1)
}

#Shows: #Prose & !~"(?i)\\b(should|must)\\b"

// These methods look at the product.
#ProductMethod: "test" | "inspection" | "analysis" | "demonstration"
// These look at the design, before any code exists.
#DesignMethod: "model-checking" | "review-of-design" | "proof"

#Expectation: {
	method!:    #ProductMethod | #DesignMethod
	level?:     "part" | "whole"
	platforms?: [...#OS] & list.MinItems(1) & list.UniqueItems()
	shows!:     #Shows
	if (method & #ProductMethod) != _|_ {level!: _}
	if (method & #DesignMethod) != _|_ {
		level?:     error("a check of the design has no level")
		platforms?: error("a check of the design has no platforms")
	}
}

#Requirement: {
	#Record...
	type!:                                  "Requirement"
	"x-afakt-requirement-status"~(status)!: #Approval
	"x-afakt-ears"!:                        #EARS
	"x-afakt-reason"!:                      #Prose
	"x-afakt-relations"!:                   #Relations & {#type: "Requirement", #retired: status == "retired"} & {"derived-from"!: _}
	"x-afakt-verification"~(checks)?: [#Slug]: #Expectation
	if status == "approved" {
		"x-afakt-verification"!: _
		if len([for _, check in checks if (check.method & #ProductMethod) != _|_ {check}]) == 0 {
			"x-afakt-verification"?: error("an approved requirement needs at least one check of the product")
		}
	}
}

#Constraint: {
	#Record...
	type!:                                 "Constraint"
	"x-afakt-constraint-status"~(status)!: #Approval
	"x-afakt-relations"?:                  #Relations & {#type: "Constraint", #retired: status == "retired"}
	"x-afakt-constraint"!: {
		"imposed-by"!: #Clause & !~"(?i)^(the )?(afakt|supervisor|guest|worker)\\b"
		fact!:         #Clause & =~"^(allows|requires|doesn't provide|forbids) " & !~"(?i)\\b(must|should|has to|needs to)\\b"
	}
	"x-afakt-consequence"!: #Prose
	"x-afakt-platforms"!:   [...#OS] & list.MinItems(1) & list.UniqueItems()
	"x-afakt-look-again"!:  #OneLine
	sources!:               [...{title!: _, ...}] // A fact without a source is an assumption.
}

#Need: {
	#Record...
	type!:                           "Need"
	title!:                          #OneLine & strings.MaxRunes(40)
	"x-afakt-need-status"~(status)!: #Approval
	"x-afakt-relations"?:            #Relations & {#type: "Need", #retired: status == "retired"}
	"x-afakt-need"!: {
		who!:        "operator" | "agent"
		"needs-to"!: #Clause & !~"(?i)^(be able to|need)\\b"
	}
}

// A part of afakt that can have requirements. Each part is a system of interest itself, with parts of its own.
#System: {
	#Record...
	type!:                             "System"
	title!:                            #Name                   // What requirements call it.
	description!:                      #Prose
	"x-afakt-system-status"~(status)!: #Approval
	"x-afakt-relations"?:              #Relations & {#type: "System", #retired: status == "retired"}
	"x-afakt-model"?:                  =~"^[a-z][A-Za-z0-9]*$" // Its identifier in the architecture model.
}

records: {
	requirements: #Requirement
	constraints:  #Constraint
	needs:        #Need
	systems:      #System
}
