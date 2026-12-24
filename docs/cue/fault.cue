// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A fault page describes one failure condition and how afakt handles it.
// //docs:faults_test checks the tables that repeat this frontmatter.
package docs

import "list"

#FaultScore: int & >=1 & <=4

#Fault: {
	#Common...
	type:                             "Fault"
	"x-afakt-fault-status"~(status)!: #Approval
	"x-afakt-fault-step"!:            #Slug

	// The code is in place, but nothing in afakt starts it yet.
	"x-afakt-fault-dormant"?: true

	// The worst outcome that the fault leads to.
	"x-afakt-fault-leads-to"!: "work-lost" | "exposed" | "service-down" | "cannot-start" | "work-blocked" | "wrong-answer" | "not-cleaned-up" | "cannot-stop" | "computer-affected"

	// What afakt does about it today. The body says what isn't built yet.
	"x-afakt-fault-response"!: "recover" | "retry" | "stop" | "fail" | "panic" | "none"

	"x-afakt-fault-severity"~(S)!:    #FaultScore
	"x-afakt-fault-probability"~(P)!: #FaultScore
	"x-afakt-fault-criticality"!:     int & S*P @rule("fault.wrong-criticality")
	"x-afakt-fault-evidence"!:        "observed" | "reproduced" | "read-in-code" | "assumed"

	// Tests that cause the fault and check what happens. An empty list is a gap.
	"x-afakt-tests"!: [...{
		test!:  =~"^[a-z][A-Za-z0-9_./-]*_test\\.go#Test[A-Za-z0-9_]+$"
		shows!: "stand-in" | "real-guest" | "real-service" | "manual"
	}]
	"x-afakt-code"!: [_, ...] & [...{
		file!:  =~"^[a-z][A-Za-z0-9_./-]*$"
		names?: [_, ...] & list.UniqueItems() & [...=~"^[A-Za-z_][A-Za-z0-9_]*$"]
	}]
	// The one system that handles it. //docs:faults_test checks that the system exists.
	"x-afakt-relations"!: #Relations & {#type: "Fault", #retired: status == "retired"} & {
		"handled-by"!: [=~"^(\\.\\./)+systems/[^/]+\\.yaml$"]
		"can-cause"?:  [...=~"^\(#PageFile)"]
	}
}

pages: "Fault": {
	frontmatter: #Fault
	outline: {
		preamble: []
		sections: ["Effect", "Cause", "Prevention", "Detection", "Handling"]
		handling: ["What afakt does", "What to do", "Not built yet"]
	}
	if frontmatter.title != _|_ {
		outline: {
			headings: [{level: 1, title: frontmatter.title, blocks: ["table", "paragraph", ...]}, ...{level: >=2}]
			sections: [for h in outline.headings if h.level == 2 {h.title}]
			handling: [for h in outline.headings if h.level == 3 {h.title}]
		}
	}
}
