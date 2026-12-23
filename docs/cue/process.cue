// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A process page holds a topic together. Its procedures and rules name it with part-of.
package docs

#ProcessPage: {
	#Common...
	#Validated...
	#status:                       S
	type:                          "Process"
	"x-afakt-relations"?:          #Relations & {#type: "Process", #retired: S == "retired"}
	"x-afakt-process-status"~(S)!: #Approval
}

#Procedure: {
	#Common...
	#Validated...
	#status:                         S
	type:                            "Procedure"
	"x-afakt-relations"?:            #Relations & {#type: "Procedure", #retired: S == "retired"}
	"x-afakt-procedure-status"~(S)!: #Approval
}

// Rules that belong to no process can be approved without a validation.
#Rules: {
	#Common...
	#Validated...
	#status:                     S
	#needed:                     *(R."part-of" != _|_) | false
	type:                        "Rules"
	"x-afakt-rules-status"~(S)!: #Approval
	"x-afakt-relations"~(R)?:    #Relations & {#type: "Rules", #retired: S == "retired"}
}

if frontmatter.type == "Process" {frontmatter: #ProcessPage}
if frontmatter.type == "Procedure" {frontmatter: #Procedure}
if frontmatter.type == "Rules" {frontmatter: #Rules}
