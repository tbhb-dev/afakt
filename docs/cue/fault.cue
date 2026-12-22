// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A fault page describes one failure condition and how afakt handles it.
// //docs:faults_test checks the tables that repeat this frontmatter.
package docs

import "list"

#FaultScore: int & >=1 & <=5

#Fault: {
	#Common...
	type:                    "Fault"
	"x-afakt-fault-status"!: #Approval
	"x-afakt-fault-area"!:   "workloads" | "launches" | "llm-gateway" | "workers" | "server"
	"x-afakt-fault-step"!:   #Slug

	// The code is in place, but nothing in afakt starts it yet.
	"x-afakt-fault-dormant"?: true

	// The worst outcome that the fault leads to.
	"x-afakt-fault-leads-to"!: "work-lost" | "exposed" | "service-down" | "cannot-start" | "work-blocked" | "wrong-answer" | "not-cleaned-up"

	// What afakt does about it today. The body says what isn't built yet.
	"x-afakt-fault-disposition"!: "recover" | "retry" | "stop" | "fail" | "panic" | "ignore"

	"x-afakt-fault-severity"~(S)!:   #FaultScore
	"x-afakt-fault-occurrence"~(O)!: #FaultScore
	"x-afakt-fault-detection"~(D)!:  #FaultScore
	"x-afakt-fault-evidence"!:       "observed" | "reproduced" | "read-in-code" | "assumed"

	// The scores decide the priority.
	let high = S == 5 || (S == 4 && (O >= 3 || D >= 3)) || (O >= 4 && D >= 4)
	let medium = S >= 3 && (O >= 3 || D >= 3)
	"x-afakt-fault-priority"!: string
	if high {"x-afakt-fault-priority": "high"}
	if !high && medium {"x-afakt-fault-priority": "medium"}
	if !high && !medium {"x-afakt-fault-priority": "low"}

	// Tests that cause the fault and check what happens. An empty list is a gap.
	"x-afakt-tests"!: [...{
		test!:  =~"^[a-z][A-Za-z0-9_./-]*_test\\.go#Test[A-Za-z0-9_]+$"
		shows!: "stand-in" | "real-guest" | "real-service" | "manual"
	}]
	"x-afakt-code"!: [_, ...] & [...{
		file!:  =~"^[a-z][A-Za-z0-9_./-]*$"
		names?: [_, ...] & list.UniqueItems() & [...=~"^[A-Za-z_][A-Za-z0-9_]*$"]
	}]
	"x-afakt-relations"?: "can-cause"!: [_, ...] & list.UniqueItems() & [...=~"^\(#PageFile)"]
}

if frontmatter.type == "Fault" {
	frontmatter: #Fault
	outline: {
		preamble: []
		headings: [{level: 1, title: frontmatter.title, blocks: ["table", "paragraph", ...]}, ...{level: >=2}]
		sections: [for h in outline.headings if h.level == 2 {h.title}]
		sections: ["Effect", "Cause", "Prevention", "Detection", "Handling"]
		handling: [for h in outline.headings if h.level == 3 {h.title}]
		handling: ["What afakt does", "What to do", "Not built yet"]
	}
}
