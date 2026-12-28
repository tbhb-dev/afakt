// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package docs

import (
	"list"
	"struct"
)

#RuleID:   =~"^[a-z][a-z0-9]*(-[a-z0-9]+)*-[0-9]{3}$"
#RuleText: #OneLine & !~"^\\s|\\s$"
#Program:  =~"^(@[a-z_]+)?//[A-Za-z0-9_./-]*:[A-Za-z0-9_.-]+$" | "af pr size" | "af pr coverage" | "bazel build" | "bazel test"

#RuleVerification: {
	method!: "test" | "inspection"
	if method == "test" {program!: #Program}
	shows!: #RuleText & #Shows & =~"\\S+\\s+\\S+\\s+\\S+" & !~"[.?!] +[A-Z`]" & !~"(?i)\\b(review|reviews|reviewed|reviewing)\\b"
}

#Rule: {
	level!:        "must" | "should"
	rule!:         #RuleText
	reason!:       #RuleText
	verification!: [#RuleVerification, ...#RuleVerification]
}

#Rules: {
	#Record...
	type!:                            "Rules"
	title!:                           #OneLine
	description!:                     #OneLine
	"x-afakt-rules-status"~(status)!: #Approval
	"x-afakt-scope"!:                 #RuleText
	"x-afakt-rules"?:                 {[#RuleID]: #Rule} & struct.MinFields(1)
	"x-afakt-retired-rules"?:         [#RuleID, ...#RuleID] & list.UniqueItems()
	if status == "retired" {
		"x-afakt-rules"?:         error("a retired file has no rules in force")
		"x-afakt-retired-rules"!: _
		"x-afakt-exceptions"?:    error("a retired file has no exceptions")
	}
	if status != "retired" {
		"x-afakt-rules"!: _
	}
	"x-afakt-exceptions"?:            [#RuleText, ...#RuleText]
	"x-afakt-paths"?:                 #Paths
	"x-afakt-relations"?:             #Relations & {#type: "Rules", #retired: status == "retired"}
}

records: rules: #Rules
