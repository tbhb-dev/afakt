// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rules

import "go.tbhb.dev/afakt/internal/domain/kblint"

// schemaRules describes the findings of the schema adapter.
func schemaRules() []kblint.Rule {
	return []kblint.Rule{
		schemaRule("page.unknown-type", false, "No schema covers a page's type.",
			"The type decides what belongs in a page.", "Use a type with a schema here."),
		schemaRule("page.missing-key", false, "A page lacks its identity or status.",
			"Readers and tools find pages by these keys.", "Add the key."),
		schemaRule("page.incomplete", true, "A page lacks a key that its type needs.",
			"Pages of one type answer the same questions.", "Add the key."),
		schemaRule("page.unknown-key", false, "A page has a key that its schema doesn't declare.",
			"Nothing reads a misspelled or misplaced key.", "Remove the key."),
		schemaRule("page.bad-value", false, "A value doesn't fit its schema.",
			"Readers and tools rely on the declared form of a value.", "Correct the value."),
		schemaRule("page.bad-outline", false, "A heading or block is in the wrong place.",
			"Pages of one type share their order.", "Correct the headings and blocks."),
		schemaRule("section.missing", true, "A page lacks a section that its type needs.",
			"Readers look for each section, even an empty one.", "Add the section."),
		schemaRule(
			"fault.wrong-criticality",
			false,
			"A fault's criticality doesn't fit its scores.",
			"It decides which faults come first.",
			"Correct it, or the severity or probability.",
		),
		schemaRule("threat.wrong-risk", false, "A threat's risk doesn't fit its other levels.",
			"It decides which threats come first.", "Correct it, or the severity or likelihood."),
		schemaRule(
			"validation.wrong",
			false,
			"A validation doesn't fit the page's status or author.",
			"The author of a page can overlook its mistakes.",
			"Approve a page only with a validation by an agent that didn't write it.",
		),
	}
}

func schemaRule(name kblint.Name, missing bool, summary, why, fix string) kblint.Rule {
	return kblint.Rule{
		Name: name, Level: kblint.Error, Missing: missing, Types: nil, Replaces: nil,
		Summary: summary, Why: why, Fix: fix, Check: kblint.SchemaCheck{},
	}
}
