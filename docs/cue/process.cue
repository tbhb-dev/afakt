// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A process page holds a topic together. Its procedures and guides name it with part-of.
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
	"x-afakt-paths"?:                #Paths
}

// Guides that belong to no process can be approved without a validation.
#Guide: {
	#Common...
	#Validated...
	#status:                     S
	#needed:                     *(R."part-of" != _|_) | false
	type:                        "Guide"
	"x-afakt-guide-status"~(S)!: #Approval
	"x-afakt-relations"~(R)?:    #Relations & {#type: "Guide", #retired: S == "retired"}
}

pages: "Process":   {frontmatter: #ProcessPage}
pages: "Procedure": {frontmatter: #Procedure}
pages: "Guide":     {frontmatter: #Guide}
