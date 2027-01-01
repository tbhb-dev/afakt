// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Pages and records with the findings that kbcue has for them, as
// "level rule start-end key: message [allowed values]".
// A change to a message shows up here. TestCheck compares them.
package testdata

import (
	"list"
	"strings"
)

cases: [...{name!: string, page!: {...}, want!: [...string]}]

// _fault is a page without mistakes, apart from the ones that a case puts into it.
_fault: {
	#set:      {...}
	#without:  [...string]
	#sections: [...string] | *["Effect", "Cause", "Prevention", "Detection", "Handling"]
	#handling: [...string] | *["What afakt does", "What to do", "Not built yet"]
	#first:    {Level: int | *1, Title: string | *"It fails", Blocks: [...string] | *["table", "paragraph", "list"]}
	#preamble: [...string] | *[]

	let given = {
		type:                        "Fault"
		title:                       "It fails"
		description:                 "It fails often."
		"x-afakt-id":                "01kd3wqvh8e7j9m2n4p6r8t0va"
		"x-afakt-fault-status":      "draft"
		generated:                   {by: "human:x", at: "2026-12-24T00:00:00Z"}
		"x-afakt-fault-step":        "run"
		"x-afakt-fault-leads-to":    "work-lost"
		"x-afakt-fault-response":    "fail"
		"x-afakt-fault-severity":    2
		"x-afakt-fault-probability": 3
		"x-afakt-fault-criticality": 6
		"x-afakt-fault-evidence":    "assumed"
		"x-afakt-tests":             []
		"x-afakt-relations": "handled-by": ["../systems/a.yaml"]
		"x-afakt-code": [{file: "a.go"}]
	}
	let set = #set
	let without = #without

	Path: "docs/src/content/docs/a.md"
	Data: {
		for key, value in given if set[key] == _|_ && !list.Contains(without, key) {(key): value}
		set
	}
	// Each key has ten bytes, and each heading too, from byte 300 on.
	Fields: {
		for index, key in [for key, _ in given {key}] if !list.Contains(without, key) {(key): {Start: 10*index + 10, End: 10*index + 19}}
		for key, _ in set if given[key] == _|_ {(key): {Start: 200, End: 209}}
	}
	Source: '\(strings.Repeat("x", 1000))'
	Outline: {
		Preamble: #preamble
		Headings: [for index, heading in list.Concat([[#first], [for title in #sections {Level: 2, Title: title, Blocks: []}], [for title in #handling {Level: 3, Title: title, Blocks: []}]]) {
			for key, value in heading {(key): value}
			At: {Start: 300 + 10*index, End: 309 + 10*index}
		}]
	}
}

cases: list.Concat([_dispatch, _faults, _others])

_dispatch: [
	{name: "specialized page", want: [], page: {"Path": "docs/src/content/docs/a.md", "Data": {"type": "Index", "title": "One", "description": "Pages.", "status": "draft", "sidebar": {"label": "Overview", "order": 1}}, "Outline": {"Preamble": ["list"], "Headings": null}}},
	{name: "specialized page through a heading", want: [], page: {"Path": "docs/src/content/docs/a.md", "Data": {"type": "Index", "title": "One", "description": "Pages.", "status": "draft", "sidebar": {"label": "Overview", "order": 1}}, "Outline": {"Preamble": null, "Headings": [{"Level": 2, "Title": "Pages", "Blocks": ["table"]}]}}},
	{name: "specialized type never uses generic", want: [
		#"error page.bad-outline 0-1 outline.hasListOrTable: hasListOrTable doesn't fit: conflicting values false and true. []"#,
	], page: {"Path": "docs/src/content/docs/a.md", "Data": {"type": "Index", "title": "One", "description": "Pages.", "status": "draft", "sidebar": {"label": "Overview", "order": 1}}}},
	{name: "dated term", want: [], page: {"Path": "docs/src/content/docs/a.md", "Data": {"type": "Term", "title": "one", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "description": "One thing.", "x-afakt-term-status": "approved", "tags": ["agents"], "updated": "2026-12-22"}}},
	{name: "time instead of a date", want: [
		#"error page.bad-value 0-1 updated: updated has to fit time.Format("2006-01-02"), not "2026-12-22T00:00:00Z". []"#,
	], page: {"Path": "docs/src/content/docs/a.md", "Data": {"type": "Term", "title": "one", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "description": "One thing.", "x-afakt-term-status": "approved", "tags": ["agents"], "updated": "2026-12-22T00:00:00Z"}}},
	{name: "unknown key", want: [
		#"error page.unknown-key 0-1 bogus: The schema has no key bogus. ["sidebar" "bibliography" "generated" "sources" "x-afakt-synonyms" "x-afakt-relations"]"#,
	], page: {"Path": "docs/src/content/docs/a.md", "Data": {"type": "Term", "title": "one", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "description": "One thing.", "x-afakt-term-status": "approved", "tags": ["agents"], "updated": "2026-12-22", "bogus": 1}}},
	{name: "independent mistakes", want: [
		#"error page.bad-value 0-1 tags: tags has to be [ "agents" | "connections" | "credentials" | "deployment" | "events" | "gateways" | "health" | "images" | "network-policy" | "programs" | "sessions" | "work" | "workflows" | "workloads", ..."agents" | "connections" | "credentials" | "deployment" | "events" | "gateways" | "health" | "images" | "network-policy" | "programs" | "sessions" | "work" | "workflows" | "workloads", ], not []. []"#,
		#"error page.missing-key 0-1 title: The key title is missing. It has to be =~"\\S" & =~"^\\S(.*\\S)?$" & !~"[`*<>\\[\\]\\r\\n]" & !~"(^|[^0-9A-Za-z_])_|_([^0-9A-Za-z_]|$)" & strings.MaxRunes(80). []"#,
	], page: {"Path": "docs/src/content/docs/a.md", "Data": {"type": "Term", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "description": "One thing.", "x-afakt-term-status": "approved", "tags": [], "updated": "2026-12-22"}}},
	{name: "generic page", want: [], page: {"Path": "docs/src/content/docs/a.md", "Data": {"type": "Overview", "title": "One", "description": "Two.", "status": "draft"}}},
	{name: "generic page without a status", want: [
		#"error page.missing-key 0-1 status: The key status is missing. It has to be string. []"#,
	], page: {"Path": "docs/src/content/docs/a.md", "Data": {"type": "Overview", "title": "One", "description": "Two."}}},
	{name: "null is not a fixed label", want: [
		#"error page.bad-value 0-1 sidebar.label: sidebar.label has to be "Overview", not null. []"#,
	], page: {"Path": "docs/src/content/docs/a.md", "Data": {"type": "Index", "title": "One", "description": "Pages.", "status": "draft", "sidebar": {"label": null}}, "Outline": {"Preamble": ["list"], "Headings": null}}},
	{name: "undeclared type", want: [
		#"error page.unknown-type 0-1 type: No schema covers the type "Standard" here. ["API Reference" "Agent Instructions" "Analysis" "Architecture" "Architecture Overview" "Asset"]"#,
	], page: {"Path": "docs/src/content/docs/a.md", "Data": {"type": "Standard", "title": "One", "description": "Two.", "status": "draft"}}},
	{name: "record type as a page", want: [
		#"error page.unknown-type 0-1 type: No schema covers the type "Rules" here. ["API Reference" "Agent Instructions" "Analysis" "Architecture" "Architecture Overview" "Asset"]"#,
	], page: {"Path": "docs/src/content/docs/a.md", "Data": {"type": "Rules", "title": "One", "description": "Two.", "status": "draft"}}},
	{name: "no type", want: [
		#"error page.missing-key 0-1 type: The key type is missing. []"#,
	], page: {"Path": "docs/src/content/docs/a.md", "Data": {"title": "One", "description": "Two.", "status": "draft"}}},
	{name: "no frontmatter", want: [
		#"error page.missing-key 0-1 type: The key type is missing. []"#,
	], page: {"Path": "docs/src/content/docs/a.md", "Data": null}},
	{name: "requirement in a deep folder", want: [], page: {"Path": "docs/src/requirements/a/b/c.yaml", "Data": {"type": "Requirement", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-requirement-status": "draft", "x-afakt-ears": {"system": "afakt", "shall": "keep it"}, "x-afakt-reason": "It matters.", "x-afakt-relations": {"derived-from": ["../needs/a.yaml"]}}}},
	{name: "constraint", want: [], page: {"Path": "docs/src/constraints/a.yaml", "Data": {"type": "Constraint", "sources": [{"resource": "https://example.com/a", "title": "A"}], "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-constraint-status": "draft", "x-afakt-constraint": {"imposed-by": "Linux", "fact": "requires access"}, "x-afakt-consequence": "It fails.", "x-afakt-platforms": ["Linux"], "x-afakt-look-again": "A new release"}}},
	{name: "alarm", want: [], page: {"Path": "docs/src/alarms/a.yaml", "Data": {"type": "Alarm", "title": "A disk is full", "description": "No space is left.", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-alarm-status": "draft", "x-afakt-alarm-level": "today", "x-afakt-alarm-affects-users": false, "x-afakt-alarm-raised-by": "server", "x-afakt-alarm-ends-when": "the disk has space", "x-afakt-alarm-without-fault": "It has no page yet.", "x-afakt-consequence": "Nothing starts."}}},
	{name: "event", want: [], page: {"Path": "docs/src/events/a.yaml", "Data": {"type": "Event", "title": "A workload changed", "description": "Its record has another state.", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-event-status": "draft", "x-afakt-event-type": "dev.afakt.workload.changed", "x-afakt-event-stream": "AFAKT_EVENTS", "x-afakt-event-sent-when": "a change commits", "x-afakt-relations": {"sent-by": ["../systems/server.yaml"]}}}},
	{name: "need", want: [], page: {"Path": "docs/src/needs/a.yaml", "Data": {"type": "Need", "title": "Easy", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-need-status": "draft", "x-afakt-need": {"who": "operator", "needs-to": "run it"}}}},
	{name: "system", want: [], page: {"Path": "docs/src/systems/a.yaml", "Data": {"type": "System", "title": "afakt", "description": "A factory.", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-system-status": "draft"}}},
	{name: "rules", want: [], page: {"Path": "docs/src/rules/engineering/a.yaml", "Data": {"type": "Rules", "title": "Shell", "description": "Scripts.", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-rules-status": "draft", "x-afakt-scope": "Every script.", "x-afakt-rules": {"shell-001": {"level": "must", "rule": "Do it.", "reason": "It helps.", "verification": [{"method": "inspection", "shows": "The script does the thing."}]}}}}},
	{name: "record from an extra source", want: [], page: {"Path": "docs/src/example/a/b.yaml", "Data": {"type": "Example", "name": "one"}}},
	{name: "bad record from an extra source", want: [
		#"error page.incomplete 0-1 name: The key name is missing. It has to be string. []"#,
	], page: {"Path": "docs/src/example/a/b.yaml", "Data": {"type": "Example"}}},
	{name: "record with a wrong calculated value", want: [
		#"error fault.wrong-criticality 0-1 length: length has to be 3, not 4. []"#,
	], page: {"Path": "docs/src/example/a/b.yaml", "Data": {"type": "Example", "name": "one", "length": 4}}},
	{name: "record without a type", want: [
		#"error page.missing-key 0-1 type: The key type is missing. It has to be "Example". []"#,
	], page: {"Path": "docs/src/example/a.yaml", "Data": {"name": "one"}}},
	{name: "folder without records", want: [
		#"error page.unknown-type 0-1 type: No schema covers the type "Example" here. []"#,
	], page: {"Path": "docs/src/examples/a.yaml", "Data": {"type": "Example", "name": "one"}}},
	{name: "record outside the docs", want: [
		#"error page.unknown-type 0-1 type: No schema covers the type "Example" here. []"#,
	], page: {"Path": "other/example/a.yaml", "Data": {"type": "Example", "name": "one"}}},
]

_faults: [
	{name: "fault without mistakes", want: [], page: _fault & {}},
	{name: "allowed value that is not in the list", want: [
		#"error page.bad-value 90-99 x-afakt-fault-response: x-afakt-fault-response has to be one of 6 values, not "hope". ["recover" "retry" "stop" "fail" "panic" "none"]"#,
	], page: _fault & {#set: "x-afakt-fault-response": "hope"}},
	{name: "wrong kind of scalar", want: [
		#"error page.bad-value 100-109 x-afakt-fault-severity: x-afakt-fault-severity has to be uint & >=1 & <=4, not "two". []"#,
	], page: _fault & {#set: "x-afakt-fault-severity": "two"}},
	{name: "number out of bounds", want: [
		#"error page.bad-value 100-109 x-afakt-fault-severity: x-afakt-fault-severity has to fit <=4, not 7. []"#,
	], page: _fault & {#set: "x-afakt-fault-severity": 7}},
	{name: "wrong product", want: [
		#"error fault.wrong-criticality 120-129 x-afakt-fault-criticality: x-afakt-fault-criticality has to be 6, not 5. []"#,
	], page: _fault & {#set: "x-afakt-fault-criticality": 5}},
	{name: "wrong product on an unfinished page", want: [
		#"error fault.wrong-criticality 120-129 x-afakt-fault-criticality: x-afakt-fault-criticality has to be 6, not 5. []"#,
	], page: _fault & {#set: {"x-afakt-fault-criticality": 5, "x-afakt-fault-status": "wip"}}},
	{name: "product that is not a number", want: [
		#"error page.bad-value 120-129 x-afakt-fault-criticality: x-afakt-fault-criticality has to be 6, not "six". []"#,
	], page: _fault & {#set: "x-afakt-fault-criticality": "six"}},
	{name: "missing product", want: [
		#"error page.incomplete 0-1 x-afakt-fault-criticality: The key x-afakt-fault-criticality is missing. It has to be 6. []"#,
	], page: _fault & {#without: ["x-afakt-fault-criticality"]}},
	{name: "product of a value out of bounds", want: [
		#"error page.bad-value 100-109 x-afakt-fault-severity: x-afakt-fault-severity has to fit <=4, not 9. []"#,
	], page: _fault & {#set: {"x-afakt-fault-severity": 9, "x-afakt-fault-criticality": 27}}},
	{name: "missing title and section", want: [
		#"error page.missing-key 0-1 title: The key title is missing. It has to be =~"\\S" & !~"[\\r\\n]". []"#,
		#"error section.missing 330-339 outline.headings[3]: The section "Prevention" is missing. Put it before "Detection". []"#,
	], page: _fault & {#without: ["title"], #sections: ["Effect", "Cause", "Detection", "Handling"]}},
	{name: "missing operand and section on a draft", want: [
		#"error page.incomplete 0-1 x-afakt-fault-severity: The key x-afakt-fault-severity is missing. It has to be uint & >=1 & <=4. []"#,
		#"error section.missing 330-339 outline.headings[3]: The section "Prevention" is missing. Put it before "Detection". []"#,
	], page: _fault & {#without: ["x-afakt-fault-severity"], #sections: ["Effect", "Cause", "Detection", "Handling"]}},
	{name: "missing operand and section on an unfinished page", want: [
		#"advice page.incomplete 0-1 x-afakt-fault-severity: The key x-afakt-fault-severity is missing. It has to be uint & >=1 & <=4. []"#,
		#"advice section.missing 330-339 outline.headings[3]: The section "Prevention" is missing. Put it before "Detection". []"#,
	], page: _fault & {#set: "x-afakt-fault-status": "wip", #without: ["x-afakt-fault-severity"], #sections: ["Effect", "Cause", "Detection", "Handling"]}},
	{name: "missing ID on a draft", want: [
		#"error page.missing-key 0-1 x-afakt-id: The key x-afakt-id is missing. It has to be =~"^[0-7][0-9a-hjkmnp-tv-z]{9}[ef][0-9a-hjkmnp-tv-z]{2}[89abrstv][0-9a-hjkmnp-tv-z]{12}$". []"#,
	], page: _fault & {#without: ["x-afakt-id"]}},
	{name: "missing ID on an unfinished page", want: [
		#"error page.missing-key 0-1 x-afakt-id: The key x-afakt-id is missing. It has to be =~"^[0-7][0-9a-hjkmnp-tv-z]{9}[ef][0-9a-hjkmnp-tv-z]{2}[89abrstv][0-9a-hjkmnp-tv-z]{12}$". []"#,
	], page: _fault & {#set: "x-afakt-fault-status": "wip", #without: ["x-afakt-id"]}},
	{name: "missing status", want: [
		#"error page.missing-key 0-1 x-afakt-fault-status: The key x-afakt-fault-status is missing. It has to be one of 4 values. ["wip" "draft" "approved" "retired"]"#,
	], page: _fault & {#without: ["x-afakt-fault-status"]}},
	{name: "missing mapping", want: [
		#"error page.missing-key 0-1 generated: The key generated is missing. It has to be a mapping with by, at. []"#,
	], page: _fault & {#without: ["generated"]}},
	{name: "missing key in a mapping", want: [
		#"error page.missing-key 60-69 generated.at: The key generated.at is missing. It has to be time.Format("2006-01-02T15:04:05Z"). []"#,
	], page: _fault & {#set: generated: by: "human:x"}},
	{name: "misspelled nested key", want: [
		#"error page.unknown-key 200-209 sidebar.lable: The schema has no key sidebar.lable. ["label" "order" "hidden"]"#,
	], page: _fault & {#set: {tags: ["a"], sidebar: {lable: "x"}}}},
	{name: "misspelled key in a list", want: [
		#"error page.unknown-key 160-169 x-afakt-code[1].name: The schema has no key x-afakt-code[1].name. ["names"]"#,
	], page: _fault & {#set: "x-afakt-code": [{file: "a.go"}, {file: "b.go", name: ["x"]}]}},
	{name: "repeated items", want: [
		#"error page.bad-value 200-209 tags: tags has to fit list.UniqueItems, not ["a", "a"]. []"#,
	], page: _fault & {#set: tags: ["a", "a"]}},
	{name: "empty list", want: [
		#"error page.bad-value 160-169 x-afakt-code: x-afakt-code has to be [{file!: =~"^[a-z][A-Za-z0-9_./-]*$"}, ...{file!: =~"^[a-z][A-Za-z0-9_./-]*$"}], not []. []"#,
	], page: _fault & {#set: "x-afakt-code": []}},
	{name: "wrong title only at its own key", want: [
		#"error page.bad-value 20-29 title: title has to be =~"\\S" & !~"[\\r\\n]", not null. []"#,
	], page: _fault & {#set: title: null}},
	{name: "too many items, one of them wrong", want: [
		#"error page.bad-value 150-159 x-afakt-relations.handled-by: x-afakt-relations.handled-by has to be [ =~"^[^/\\s#:][^\\s#:]*\\.(mdx?|yaml)$" & =~"^(\\.\\./)+systems/[^/]+\\.yaml$" | =~"^(\\.|\\.\\.(/\\.\\.)*)$" & =~"^(\\.\\./)+systems/[^/]+\\.yaml$", ], not ["b.md", "../systems/a.yaml"]. []"#,
	], page: _fault & {#set: "x-afakt-relations": "handled-by": ["b.md", "../systems/a.yaml"]}},
	{name: "relation that needs another status", want: [
		#"error page.bad-value 150-159 x-afakt-relations.superseded-by: x-afakt-relations.superseded-by isn't allowed here: only a retired page or record can have superseded-by. []"#,
	], page: _fault & {#set: "x-afakt-relations": {"handled-by": ["../systems/a.yaml"], "superseded-by": ["b.md"]}}},
	{name: "two independent mistakes", want: [
		#"error page.bad-value 130-139 x-afakt-fault-evidence: x-afakt-fault-evidence has to be one of 4 values, not "none". ["observed" "reproduced" "read-in-code" "assumed"]"#,
		#"error page.bad-value 90-99 x-afakt-fault-response: x-afakt-fault-response has to be one of 6 values, not "hope". ["recover" "retry" "stop" "fail" "panic" "none"]"#,
	], page: _fault & {#set: {"x-afakt-fault-response": "hope", "x-afakt-fault-evidence": "none"}}},
	{name: "wrong value and missing section", want: [
		#"error page.bad-value 90-99 x-afakt-fault-response: x-afakt-fault-response has to be one of 6 values, not "hope". ["recover" "retry" "stop" "fail" "panic" "none"]"#,
		#"error section.missing 330-339 outline.headings[3]: The section "Prevention" is missing. Put it before "Detection". []"#,
	], page: _fault & {#set: "x-afakt-fault-response": "hope", #sections: ["Effect", "Cause", "Detection", "Handling"]}},
	{name: "wrong value, repeated items and another title in the body", want: [
		#"error page.bad-outline 300-309 outline.headings[0]: outline.headings[0] has to be { level: 1 title: "It fails" blocks: ["table", "paragraph", ...string] }, not { blocks: ["table", "paragraph", "list"] level: 1 title: "It broke" }. []"#,
		#"error page.bad-value 200-209 tags: tags has to fit list.UniqueItems, not ["a", "a"]. []"#,
		#"error page.bad-value 90-99 x-afakt-fault-response: x-afakt-fault-response has to be one of 6 values, not "hope". ["recover" "retry" "stop" "fail" "panic" "none"]"#,
	], page: _fault & {#set: {"x-afakt-fault-response": "hope", tags: ["a", "a"]}, #first: Title: "It broke"}},
	{name: "unknown key in a list and missing section", want: [
		#"error page.unknown-key 160-169 x-afakt-code[0].name: The schema has no key x-afakt-code[0].name. ["names"]"#,
		#"error section.missing 330-339 outline.headings[3]: The section "Prevention" is missing. Put it before "Detection". []"#,
	], page: _fault & {#set: "x-afakt-code": [{file: "a.go", name: ["x"]}], #sections: ["Effect", "Cause", "Detection", "Handling"]}},
	{name: "unknown key in a mapping and wrong outline", want: [
		#"error page.bad-outline 300-309 outline.headings[0]: outline.headings[0] has to be { level: 1 title: "It fails" blocks: ["table", "paragraph", ...string] }, not { blocks: ["table", "paragraph", "list"] level: 1 title: "It broke" }. []"#,
		#"error page.bad-outline 310-319 outline.headings[1]: The section "Efect" doesn't belong here. The order is ["Effect" "Cause" "Prevention" "Detection" "Handling"]. []"#,
		#"error page.unknown-key 60-69 generated.to: The schema has no key generated.to. ["x-afakt-contributors"]"#,
		#"error section.missing 999-1000 outline.sections: The section "Handling" is missing. Put it at the end of the page. []"#,
	], page: _fault & {#set: generated: {by: "human:x", at: "2026-12-24T00:00:00Z", to: "x"}, #sections: ["Efect", "Cause", "Prevention", "Detection"], #first: Title: "It broke"}},
	{name: "key that needs another status and missing section", want: [
		#"error page.bad-value 150-159 x-afakt-relations.superseded-by: x-afakt-relations.superseded-by isn't allowed here: only a retired page or record can have superseded-by. []"#,
		#"error section.missing 330-339 outline.headings[3]: The section "Prevention" is missing. Put it before "Detection". []"#,
	], page: _fault & {#set: "x-afakt-relations": {"handled-by": ["../systems/a.yaml"], "superseded-by": ["b.md"]}, #sections: ["Effect", "Cause", "Detection", "Handling"]}},
	{name: "misspelled key", want: [
		#"error page.unknown-key 200-209 x-afakt-fault-respones: The schema has no key x-afakt-fault-respones. ["x-afakt-fault-response"]"#,
	], page: _fault & {#set: "x-afakt-fault-respones": "fail", #without: ["x-afakt-fault-response"]}},
	{name: "unknown key, wrong value and another title in the body", want: [
		#"error page.bad-outline 300-309 outline.headings[0]: outline.headings[0] has to be { level: 1 title: "It fails" blocks: ["table", "paragraph", ...string] }, not { blocks: ["table", "paragraph", "list"] level: 1 title: "It broke" }. []"#,
		#"error page.bad-value 100-109 x-afakt-fault-severity: x-afakt-fault-severity has to fit <=4, not 9. []"#,
		#"error page.unknown-key 200-209 bogus: The schema has no key bogus. ["bibliography" "resource" "sidebar" "sources" "stale_after" "tags"]"#,
	], page: _fault & {#set: {"x-afakt-fault-severity": 9, "x-afakt-fault-criticality": 5, bogus: 1}, #first: Title: "It broke"}},
	{name: "last section missing with its subsections", want: [
		#"error section.missing 999-1000 outline.sections: The section "Handling" is missing. Put it at the end of the page. []"#,
	], page: _fault & {#sections: ["Effect", "Cause", "Prevention", "Detection"], #handling: []}},
	{name: "only subsections missing", want: [
		#"error section.missing 360-369 outline.headings[6]: The section "What afakt does" is missing. Put it before "What to do". []"#,
		#"error section.missing 999-1000 outline.handling: The section "Not built yet" is missing. Put it at the end of the page. []"#,
	], page: _fault & {#handling: ["What to do"]}},
	{name: "sections in another order", want: [
		#"error page.bad-outline 310-319 outline.headings[1]: The section "Cause" doesn't belong here. The order is ["Effect" "Cause" "Prevention" "Detection" "Handling"]. []"#,
	], page: _fault & {#sections: ["Cause", "Effect", "Prevention", "Detection", "Handling"]}},
	{name: "section with another title", want: [
		#"error page.bad-outline 330-339 outline.headings[3]: The section "Avoidance" doesn't belong here. The order is ["Effect" "Cause" "Prevention" "Detection" "Handling"]. []"#,
	], page: _fault & {#sections: ["Effect", "Cause", "Avoidance", "Detection", "Handling"]}},
	{name: "two mistyped sections", want: [
		#"error page.bad-outline 310-319 outline.headings[1]: The section "Efect" doesn't belong here. The order is ["Effect" "Cause" "Prevention" "Detection" "Handling"]. []"#,
		#"error page.bad-outline 330-339 outline.headings[3]: The section "Preventoin" doesn't belong here. The order is ["Effect" "Cause" "Prevention" "Detection" "Handling"]. []"#,
	], page: _fault & {#sections: ["Efect", "Cause", "Preventoin", "Detection", "Handling"]}},
	{name: "two mistyped sections and another one missing", want: [
		#"error page.bad-outline 310-319 outline.headings[1]: The section "Efect" doesn't belong here. The order is ["Effect" "Cause" "Prevention" "Detection" "Handling"]. []"#,
		#"error page.bad-outline 330-339 outline.headings[3]: The section "Preventoin" doesn't belong here. The order is ["Effect" "Cause" "Prevention" "Detection" "Handling"]. []"#,
		#"error section.missing 340-349 outline.headings[4]: The section "Detection" is missing. Put it before "Handling". []"#,
	], page: _fault & {#sections: ["Efect", "Cause", "Preventoin", "Handling"]}},
	{name: "missing section between two mistyped ones", want: [
		#"error page.bad-outline 310-319 outline.headings[1]: The section "Efect" doesn't belong here. The order is ["Effect" "Cause" "Prevention" "Detection" "Handling"]. []"#,
		#"error page.bad-outline 320-329 outline.headings[2]: The section "Preventoin" doesn't belong here. The order is ["Effect" "Cause" "Prevention" "Detection" "Handling"]. []"#,
		#"error section.missing 320-329 outline.headings[2]: The section "Cause" is missing. Put it before "Preventoin". []"#,
	], page: _fault & {#sections: ["Efect", "Preventoin", "Detection", "Handling"]}},
	{name: "two neighbors with other titles", want: [
		#"error page.bad-outline 330-339 outline.headings[3]: The section "Protection" doesn't belong here. The order is ["Effect" "Cause" "Prevention" "Detection" "Handling"]. []"#,
		#"error page.bad-outline 340-349 outline.headings[4]: The section "Detektion" doesn't belong here. The order is ["Effect" "Cause" "Prevention" "Detection" "Handling"]. []"#,
	], page: _fault & {#sections: ["Effect", "Cause", "Protection", "Detektion", "Handling"]}},
	{name: "section in the wrong place and a mistyped one", want: [
		#"error page.bad-outline 310-319 outline.headings[1]: The section "Cause" doesn't belong here. The order is ["Effect" "Cause" "Prevention" "Detection" "Handling"]. []"#,
		#"error page.bad-outline 330-339 outline.headings[3]: The section "Preventoin" doesn't belong here. The order is ["Effect" "Cause" "Prevention" "Detection" "Handling"]. []"#,
	], page: _fault & {#sections: ["Cause", "Effect", "Preventoin", "Detection", "Handling"]}},
	{name: "missing section and an extra one", want: [
		#"error page.bad-outline 350-359 outline.headings[5]: The section "More" doesn't belong here. The order is ["Effect" "Cause" "Prevention" "Detection" "Handling"]. []"#,
		#"error section.missing 330-339 outline.headings[3]: The section "Prevention" is missing. Put it before "Detection". []"#,
	], page: _fault & {#sections: ["Effect", "Cause", "Detection", "Handling", "More"]}},
	{name: "missing section and no subsections", want: [
		#"error section.missing 330-339 outline.headings[3]: The section "Prevention" is missing. Put it before "Detection". []"#,
		#"error section.missing 999-1000 outline.handling: The section "Not built yet" is missing. Put it at the end of the page. []"#,
		#"error section.missing 999-1000 outline.handling: The section "What afakt does" is missing. Put it at the end of the page. []"#,
		#"error section.missing 999-1000 outline.handling: The section "What to do" is missing. Put it at the end of the page. []"#,
	], page: _fault & {#sections: ["Effect", "Cause", "Detection", "Handling"], #handling: []}},
	{name: "extra section", want: [
		#"error page.bad-outline 360-369 outline.headings[6]: The section "More" doesn't belong here. The order is ["Effect" "Cause" "Prevention" "Detection" "Handling"]. []"#,
	], page: _fault & {#sections: ["Effect", "Cause", "Prevention", "Detection", "Handling", "More"]}},
	{name: "wrong opening blocks", want: [
		#"error page.bad-outline 300-309 outline.headings[0]: outline.headings[0] has to be { level: 1 title: "It fails" blocks: ["table", "paragraph", ...string] }, not { blocks: ["paragraph"] level: 1 title: "It fails" }. []"#,
	], page: _fault & {#first: Blocks: ["paragraph"]}},
	{name: "another title in the body", want: [
		#"error page.bad-outline 300-309 outline.headings[0]: outline.headings[0] has to be { level: 1 title: "It fails" blocks: ["table", "paragraph", ...string] }, not { blocks: ["table", "paragraph", "list"] level: 1 title: "It broke" }. []"#,
	], page: _fault & {#first: Title: "It broke"}},
	{name: "text before the title", want: [
		#"error page.bad-outline 0-1 outline.preamble: outline.preamble has to be [], not ["paragraph"]. []"#,
	], page: _fault & {#preamble: ["paragraph"]}},
	{name: "no title in the body", want: [
		#"error page.bad-outline 300-309 outline.headings[0]: outline.headings[0] has to be { level: 1 title: "It fails" blocks: ["table", "paragraph", ...string] }, not { blocks: ["table", "paragraph", "list"] level: 2 title: "Effect" }. []"#,
	], page: _fault & {#first: {Level: 2, Title: "Effect"}, #sections: ["Cause", "Prevention", "Detection", "Handling"], #preamble: ["table"]}},
]

_guide: {
	type:                   "Guide"
	title:                  "How"
	description:            "How to."
	"x-afakt-id":           "01kd3wqvh8e7j9m2n4p6r8t0va"
	generated:              {by: "agent:a", at: "2026-12-24T00:00:00Z"}
	"x-afakt-guide-status": string
	...
}
_validation: {by: string | *"agent:b", at: "2026-12-24T00:00:00Z", evidence: "https://example.com/a"}
_security: {
	type:        "Threat"
	title:       string | *"Bad (R7)"
	description: "Bad."
	status:      "draft"
	tags:        ["a"]
	updated:     "2026-12-24"
	sidebar: order: int | *7
	"x-afakt-id":                "01kd3wqvh8e7j9m2n4p6r8t0va"
	"x-afakt-label":             string | *"R7"
	"x-afakt-threat-severity":   string | *"high"
	"x-afakt-threat-likelihood": string | *"possible"
	"x-afakt-threat-risk":       string | *"high"
	"x-afakt-layers":            ["L1"]
	"x-afakt-asi":               ["T1"]
	"x-afakt-relations": "carried-out-by": ["../actors/a.md"]
}
_sections: {
	#title:   string
	#level:   int | *2
	#titles:  [...string]
	#blocks:  [...string] | *["paragraph"]
	Headings: list.Concat([[{Level: 1, Title: #title, Blocks: ["paragraph"]}], [for title in #titles {Level: 2, Title: title, Blocks: #blocks}]])
}

_others: [
	{name: "approved with a validation", want: [], page: {Path: "docs/src/content/docs/a.md", Data: _guide & {"x-afakt-guide-status": "approved", "x-afakt-validation": _validation}}},
	{name: "unapproved with a validation", want: [
		#"error validation.wrong 0-1 x-afakt-validation: x-afakt-validation isn't allowed here: a page that isn't approved yet can't have a validation. []"#,
	], page: {Path: "docs/src/content/docs/a.md", Data: _guide & {"x-afakt-guide-status": "draft", "x-afakt-validation": _validation}}},
	{name: "validation by the author", want: [
		#"error validation.wrong 0-1 x-afakt-validation.by: x-afakt-validation.by isn't allowed here: the agent that wrote the page can't validate it. []"#,
	], page: {Path: "docs/src/content/docs/a.md", Data: _guide & {"x-afakt-guide-status": "approved", "x-afakt-validation": _validation & {by: "agent:a"}}}},
	{name: "validation by a person", want: [
		#"error page.bad-value 0-1 x-afakt-validation.by: x-afakt-validation.by has to be =~"^agent:[a-z0-9][a-z0-9_]*$" & !="agent:a" | =~"^(claude-code|codex|antigravity)/[A-Za-z0-9][A-Za-z0-9._-]*$", not "human:x". []"#,
	], page: {Path: "docs/src/content/docs/a.md", Data: _guide & {"x-afakt-guide-status": "approved", "x-afakt-validation": _validation & {by: "human:x"}}}},
	{name: "validation without its proof", want: [
		#"error page.incomplete 0-1 x-afakt-validation.evidence: The key x-afakt-validation.evidence is missing. It has to be =~"^https://\\S+$" | =~"^[0-7][0-9a-hjkmnp-tv-z]{9}[ef][0-9a-hjkmnp-tv-z]{2}[89abrstv][0-9a-hjkmnp-tv-z]{12}$". []"#,
	], page: {Path: "docs/src/content/docs/a.md", Data: _guide & {"x-afakt-guide-status": "approved", "x-afakt-validation": {by: "agent:b", at: "2026-12-24T00:00:00Z"}}}},
	{name: "approved without a validation", want: [
		#"error validation.wrong 0-1 x-afakt-validation: The key x-afakt-validation is missing. It has to be a mapping with by, at, evidence. []"#,
	], page: {Path: "docs/src/content/docs/a.md", Data: _guide & {"x-afakt-guide-status": "approved", "x-afakt-relations": "part-of": ["b.md"]}}},
	{name: "threat with site bibliography", want: [], page: {Path: "docs/src/content/docs/a.md", Data: _security & {bibliography: false}, Outline: _sections & {#title: "Bad (R7)", #titles: ["Attack", "Controls", "Residual"]}}},
	{name: "risk that the matrix does not have", want: [
		#"error threat.wrong-risk 0-1 x-afakt-threat-risk: x-afakt-threat-risk has to be "high", not "low". []"#,
	], page: {Path: "docs/src/content/docs/a.md", Data: _security & {"x-afakt-threat-risk": "low"}, Outline: _sections & {#title: "Bad (R7)", #titles: ["Attack", "Controls", "Residual"]}}},
	{name: "risk that is not a risk", want: [
		#"error page.bad-value 0-1 x-afakt-threat-risk: x-afakt-threat-risk has to be "high", not "none". []"#,
	], page: {Path: "docs/src/content/docs/a.md", Data: _security & {"x-afakt-threat-risk": "none"}, Outline: _sections & {#title: "Bad (R7)", #titles: ["Attack", "Controls", "Residual"]}}},
	{name: "unknown severity hides the risk", want: [
		#"error page.bad-value 0-1 x-afakt-threat-severity: x-afakt-threat-severity has to be one of 4 values, not "none". ["low" "medium" "high" "critical"]"#,
	], page: {Path: "docs/src/content/docs/a.md", Data: _security & {"x-afakt-threat-severity": "none"}, Outline: _sections & {#title: "Bad (R7)", #titles: ["Attack", "Controls", "Residual"]}}},
	{name: "label and order that disagree", want: [
		#"error page.bad-value 0-1 sidebar.order: sidebar.order has to be 7, not 8. []"#,
	], page: {Path: "docs/src/content/docs/a.md", Data: _security & {sidebar: order: 8}, Outline: _sections & {#title: "Bad (R7)", #titles: ["Attack", "Controls", "Residual"]}}},
	{name: "title without its label", want: [
		#"error page.bad-value 0-1 title: title has to fit strings.HasSuffix(" (R7)"), not "Bad". []"#,
	], page: {Path: "docs/src/content/docs/a.md", Data: _security & {title: "Bad"}, Outline: _sections & {#title: "Bad", #titles: ["Attack", "Controls", "Residual"]}}},
	{name: "missing title that has no label in the body", want: [
		#"error page.missing-key 0-1 title: The key title is missing. It has to be =~"\\S" & !~"[\\r\\n]". []"#,
	], page: {Path: "docs/src/content/docs/a.md", Data: {for key, value in _security & {title: "Bad (R7)"} if key != "title" {(key): value}}, Outline: _sections & {#title: "Bad", #titles: ["Attack"]}}},
	{name: "two events in a requirement", want: [
		#"error page.bad-value 0-1 x-afakt-ears: x-afakt-ears has to fit list.MaxItems(1), not { if: "it fails" shall: "keep it" system: "afakt" when: "it ends" }. []"#,
	], page: {Path: "docs/src/requirements/a.yaml", Data: {type: "Requirement", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-requirement-status": "draft", "x-afakt-ears": {system: "afakt", shall: "keep it", when: "it ends", if: "it fails"}, "x-afakt-reason": "It matters.", "x-afakt-relations": "derived-from": ["../needs/a.yaml"]}}},
	{name: "approved requirement with a check of the design only", want: [
		#"error page.bad-value 0-1 x-afakt-verification: x-afakt-verification isn't allowed here: an approved requirement needs at least one check of the product. []"#,
	], page: {Path: "docs/src/requirements/a.yaml", Data: {type: "Requirement", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-requirement-status": "approved", "x-afakt-ears": {system: "afakt", shall: "keep it"}, "x-afakt-reason": "It matters.", "x-afakt-relations": "derived-from": ["../needs/a.yaml"], "x-afakt-verification": model: {method: "model-checking", shows: "Nothing gets lost."}}}},
	{name: "check of the design with a level", want: [
		#"error page.bad-value 0-1 x-afakt-verification.model.level: x-afakt-verification.model.level isn't allowed here: a check of the design has no level. []"#,
	], page: {Path: "docs/src/requirements/a.yaml", Data: {type: "Requirement", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-requirement-status": "draft", "x-afakt-ears": {system: "afakt", shall: "keep it"}, "x-afakt-reason": "It matters.", "x-afakt-relations": "derived-from": ["../needs/a.yaml"], "x-afakt-verification": model: {method: "proof", level: "part", shows: "Nothing gets lost."}}}},
	{name: "record without an ID, status and title", want: [
		#"error page.incomplete 0-1 title: The key title is missing. It has to be =~"\\S" & !~"[\\r\\n]" & strings.MaxRunes(40). []"#,
		#"error page.missing-key 0-1 x-afakt-id: The key x-afakt-id is missing. It has to be =~"^[0-7][0-9a-hjkmnp-tv-z]{9}[ef][0-9a-hjkmnp-tv-z]{2}[89abrstv][0-9a-hjkmnp-tv-z]{12}$". []"#,
		#"error page.missing-key 0-1 x-afakt-need-status: The key x-afakt-need-status is missing. It has to be one of 4 values. ["wip" "draft" "approved" "retired"]"#,
	], page: {Path: "docs/src/needs/a.yaml", Data: {type: "Need", "x-afakt-need": {who: "operator", "needs-to": "run it"}}}},
	{name: "record in the folder of another type", want: [
		#"error page.bad-value 0-1 type: type has to be "Need", not "Need List". []"#,
	], page: {Path: "docs/src/needs/a.yaml", Data: {type: "Need List", title: "A", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-need-status": "draft", "x-afakt-need": {who: "operator", "needs-to": "run it"}}}},
	{name: "requirement without a status", want: [
		#"error page.incomplete 0-1 x-afakt-ears: The key x-afakt-ears is missing. It has to be a mapping with system, shall. []"#,
		#"error page.incomplete 0-1 x-afakt-relations: The key x-afakt-relations is missing. It has to be a mapping with derived-from. []"#,
		#"error page.missing-key 0-1 x-afakt-requirement-status: The key x-afakt-requirement-status is missing. It has to be one of 4 values. ["wip" "draft" "approved" "retired"]"#,
	], page: {Path: "docs/src/requirements/a.yaml", Data: {type: "Requirement", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-reason": "It matters."}}},
	{name: "guide without a status", want: [
		#"error page.missing-key 0-1 x-afakt-guide-status: The key x-afakt-guide-status is missing. It has to be one of 4 values. ["wip" "draft" "approved" "retired"]"#,
	], page: {Path: "docs/src/content/docs/a.md", Data: {for key, value in _guide if key != "x-afakt-guide-status" {(key): value}}}},
	{name: "guide without a writer", want: [
		#"error page.missing-key 0-1 generated.by: The key generated.by is missing. It has to be =~"^human:[a-z0-9][a-z0-9._-]*$" | =~"^process:[a-z0-9][a-z0-9._/-]*$" | =~"^agent:[a-z0-9][a-z0-9_]*$" | =~"^(claude-code|codex|antigravity)/[A-Za-z0-9][A-Za-z0-9._-]*$". []"#,
	], page: {Path: "docs/src/content/docs/a.md", Data: {for key, value in _guide if key != "generated" {(key): value}, "x-afakt-guide-status": "draft", generated: at: "2026-12-24T00:00:00Z"}}},
	{name: "guide without a type of relation", want: [
		#"error page.unknown-key 0-1 x-afakt-relations.part-off: The schema has no key x-afakt-relations.part-off. ["superseded-by" "part-of" "derived-from"]"#,
	], page: {Path: "docs/src/content/docs/a.md", Data: _guide & {"x-afakt-guide-status": "draft", "x-afakt-relations": {"part-off": ["a.md"]}}}},
	{name: "rule without a method", want: [
		#"error page.incomplete 0-1 x-afakt-rules.shell-001.verification[0].method: The key x-afakt-rules.shell-001.verification[0].method is missing. It has to be one of 2 values. ["test" "inspection"]"#,
	], page: {Path: "docs/src/rules/a.yaml", Data: {type: "Rules", title: "Shell", description: "Scripts.", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-rules-status": "draft", "x-afakt-scope": "Every script.", "x-afakt-rules": "shell-001": {level: "must", rule: "Do it.", reason: "It helps.", verification: [{shows: "The script does the thing."}]}}}},
	{name: "topic without rules", want: [
		#"error page.bad-value 0-1 x-afakt-rules: x-afakt-rules has to fit struct.MinFields(1), not {}. []"#,
	], page: {Path: "docs/src/rules/a.yaml", Data: {type: "Rules", title: "Shell", description: "Scripts.", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-rules-status": "draft", "x-afakt-scope": "Every script.", "x-afakt-rules": {}}}},
	{name: "retired topic without active rules", want: [], page: {Path: "docs/src/rules/a.yaml", Data: {type: "Rules", title: "Shell", description: "Retired.", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-rules-status": "retired", "x-afakt-scope": "Formerly scripts.", "x-afakt-retired-rules": ["shell-001"]}}},
	{name: "retired topic without retired IDs", want: [
		#"error page.incomplete 0-1 x-afakt-retired-rules: The key x-afakt-retired-rules is missing. It has to be [=~"^[a-z][a-z0-9]*(-[a-z0-9]+)*-[0-9]{3}$", ...=~"^[a-z][a-z0-9]*(-[a-z0-9]+)*-[0-9]{3}$"]. []"#,
	], page: {Path: "docs/src/rules/a.yaml", Data: {type: "Rules", title: "Shell", description: "Retired.", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-rules-status": "retired", "x-afakt-scope": "Formerly scripts."}}},
	{name: "retired topic with active rules", want: [
		#"error page.bad-value 0-1 x-afakt-rules: x-afakt-rules isn't allowed here: a retired file has no rules in force. []"#,
	], page: {Path: "docs/src/rules/a.yaml", Data: {type: "Rules", title: "Shell", description: "Retired.", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-rules-status": "retired", "x-afakt-scope": "Formerly scripts.", "x-afakt-retired-rules": ["shell-002"], "x-afakt-rules": {"shell-001": {level: "must", rule: "Do it.", reason: "It helps.", verification: [{method: "inspection", shows: "The script does the thing."}]}}}}},
	{name: "retired topic with empty active map", want: [
		#"error page.bad-value 0-1 x-afakt-rules: x-afakt-rules isn't allowed here: a retired file has no rules in force. []"#,
	], page: {Path: "docs/src/rules/a.yaml", Data: {type: "Rules", title: "Shell", description: "Retired.", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-rules-status": "retired", "x-afakt-scope": "Formerly scripts.", "x-afakt-retired-rules": ["shell-001"], "x-afakt-rules": {}}}},
	{name: "draft topic without rules map", want: [
		#"error page.incomplete 0-1 x-afakt-rules: The key x-afakt-rules is missing. It has to be _ & struct.MinFields(1) & {[#RuleID]: #Rule} & _. []"#,
	], page: {Path: "docs/src/rules/a.yaml", Data: {type: "Rules", title: "Shell", description: "Scripts.", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-rules-status": "draft", "x-afakt-scope": "Every script."}}},
	{name: "wip topic without rules map", want: [
		#"advice page.incomplete 0-1 x-afakt-rules: The key x-afakt-rules is missing. It has to be _ & struct.MinFields(1) & {[#RuleID]: #Rule} & _. []"#,
	], page: {Path: "docs/src/rules/a.yaml", Data: {type: "Rules", title: "Shell", description: "Scripts.", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-rules-status": "wip", "x-afakt-scope": "Every script."}}},
	{name: "active topic with past retirements", want: [], page: {Path: "docs/src/rules/a.yaml", Data: {type: "Rules", title: "Shell", description: "Scripts.", "x-afakt-id": "01kd3wqvh8e7j9m2n4p6r8t0va", "x-afakt-rules-status": "approved", "x-afakt-scope": "Every script.", "x-afakt-retired-rules": ["shell-002"], "x-afakt-rules": {"shell-001": {level: "must", rule: "Do it.", reason: "It helps.", verification: [{method: "inspection", shows: "The script does the thing."}]}}}}},
]
