// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package docs

import "list"

// Export the registry with: cue export docs/cue/{relations,common,definitions}.cue -e relations
// "*" matches every source type, "=" matches the source type, and URL is external.
relations: [=~"^[a-z]+(-[a-z]+)*$"]: {
	says!:  string
	back!:  string
	pairs!: {[string]: [string, ...string]}
	one:    [...string] | *[]
	// Types that may say with an empty list that there is no target.
	empty: [...string] | *[]
}

relations: {
	"part-of": {says: "is part of", back: "Contains", pairs: {
		"Procedure":      ["Process"]
		"Guide":          ["Process"]
		"System":         ["System"]
		"Requirement":    ["Requirement"]
		"RFC Page":       ["RFC", "Web UI RFC"]
		"Relationship":   ["Object"]
		"Call to Action": ["Object"]
		"Attribute":      ["Object"]
	}, one: ["Procedure", "Guide", "System", "RFC Page", "Relationship", "Call to Action", "Attribute"]}
	"depends-on": {says: "needs", back: "Needed by", pairs: {
		"RFC":         ["RFC", "Web UI RFC", "URL"]
		"Web UI RFC":  ["RFC", "Web UI RFC", "URL"]
		"Requirement": ["Requirement", "Security Assumption", "URL"]
	}}
	"explained-by": {says: "is explained by", back: "Explains", pairs: {
		"Rules": ["Guide", "URL"]
	}}
	"see-also": {says: "is related to", back: "Related to", pairs: {
		"Rules": ["Rules", "URL"]
	}}
	"derived-from": {says: "comes from", back: "Led to", pairs: {
		"Requirement":  ["Need", "Constraint", "Requirement", "Threat", "Host Guarantee", "RFC", "Web UI RFC", "URL"]
		"Architecture": ["RFC", "Web UI RFC", "URL"]
		"Term":         ["RFC", "Web UI RFC", "URL"]
		"Process":      ["RFC", "Web UI RFC", "URL"]
		"Procedure":    ["RFC", "Web UI RFC", "URL"]
		"Rules":        ["RFC", "Web UI RFC", "URL"]
		"Guide":        ["RFC", "Web UI RFC", "URL"]
	}}
	"superseded-by": {says: "is replaced by", back: "Replaces", pairs: {
		"*": ["="]
	}}
	"will-replace": {says: "will replace", back: "To be replaced by", pairs: {
		"Architecture": ["Architecture"]
	}, one: ["Architecture"]}
	"describes": {says: "describes", back: "Described by", pairs: {
		"Architecture": ["System", "Requirement", "Constraint", "Security Control", "Threat"]
	}}
	"alias-of": {says: "is another name for", back: "Also called", pairs: {
		"Term Alias": ["Term"]
	}, one: ["Term Alias"]}
	"distinct-from": {says: "isn't the same as", back: "Isn't the same as", pairs: {
		"Term": ["Term"]
	}}
	"can-cause": {says: "can cause", back: "Can be caused by", pairs: {
		"Fault": ["Fault"]
	}}
	"can-break": {says: "can break", back: "Can be broken by", pairs: {
		"Fault": ["Requirement"]
	}}
	"detects": {says: "goes off for", back: "Detected by", pairs: {
		"Alarm": ["Fault"]
	}}
	"handled-by": {says: "is handled by", back: "Handles", pairs: {
		"Alarm": ["Procedure"]
		"Fault": ["System"]
	}, one: ["Fault"]}
	"sent-by": {says: "is sent by", back: "Sends", pairs: {
		"Event": ["System"]
	}, one: ["Event"]}
	"read-by": {says: "is read by", back: "Reads", pairs: {
		"Event": ["System"]
	}}
	"suppressed-by": {says: "is hidden while this is active:", back: "Hides", pairs: {
		"Alarm": ["Alarm"]
	}}
	"mitigates": {says: "makes less likely or less harmful", back: "Mitigated by", pairs: {
		"Security Control": ["Threat", "URL"]
	}}
	"satisfies": {says: "makes true", back: "Satisfied by", pairs: {
		"Security Control": ["Host Guarantee", "URL"]
	}}
	"protected-by": {says: "is protected by", back: "Protects", pairs: {
		"Asset":          ["Security Control"]
		"Trust Boundary": ["Security Control"]
	}, empty: ["Asset", "Trust Boundary"]}
	"carried-out-by": {says: "is carried out by", back: "Can carry out", pairs: {
		"Threat": ["Threat Actor"]
	}}
	"crosses": {says: "crosses", back: "Crossed by", pairs: {
		"Asset": ["Trust Boundary"]
	}}
	"relied-on-by": {says: "is relied on by", back: "Relies on", pairs: {
		"Security Assumption": ["Trust Boundary"]
	}}
	"goes-from": {says: "goes from", back: "Starts here", pairs: {
		"Trust Boundary": ["Trust Zone"]
	}, one: ["Trust Boundary"]}
	"goes-to": {says: "goes to", back: "Ends here", pairs: {
		"Trust Boundary": ["Trust Zone"]
	}, one: ["Trust Boundary"]}
}

// A closed block for a single source type. Each item is a unique file target or allowed URL.
#Relations: {
	#type:    string
	#retired: bool | *false
	for name, relation in relations
	for from, targets in relation.pairs
	if from == #type || from == "*" {
		if list.Contains(targets, "URL") {
			(name)?: [#Target | #URL, ...#Target | #URL] & list.UniqueItems()
		}
		if !list.Contains(targets, "URL") {
			if list.Contains(relation.empty, #type) {(name)?: [...#Target] & list.UniqueItems()}
			if !list.Contains(relation.empty, #type) {(name)?: [#Target, ...#Target] & list.UniqueItems()}
		}
		if list.Contains(relation.one, #type) {(name)?: list.MaxItems(1)}
	}
	if !#retired {"superseded-by"?: error("only a retired page or record can have superseded-by")}
}
