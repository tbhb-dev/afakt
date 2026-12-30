// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"fmt"
	"maps"
	"slices"
)

// Rule is a rule that the file of a topic has in force or lists as retired.
type Rule struct {
	ID      string
	Key     string // The field that has it, such as x-afakt-retired-rules[1].
	Retired bool
	Level   string // Empty for a retired rule.
	Text    string // Empty for a retired rule.
}

// Rules lists the rules in force by ID, and then the retired ones in the order of
// the file. Only a readable record of type Rules has any, and one whose status is
// retired has none in force.
func (p *Page) Rules() []Rule {
	if p.Unreadable != "" || !IsRecord(p.Path) || p.Type() != "Rules" {
		return nil
	}

	var rules []Rule

	if p.Status() != "retired" {
		active, _ := p.Data["x-afakt-rules"].(map[string]any)
		for _, id := range slices.Sorted(maps.Keys(active)) {
			fields, _ := active[id].(map[string]any)
			level, _ := fields["level"].(string)
			text, _ := fields["rule"].(string)
			rules = append(rules, Rule{
				ID: id, Key: "x-afakt-rules." + id, Retired: false, Level: level, Text: text,
			})
		}
	}

	retired, _ := p.Data["x-afakt-retired-rules"].([]any)
	for index, value := range retired {
		if id, ok := value.(string); ok {
			key := fmt.Sprintf("x-afakt-retired-rules[%d]", index)
			rules = append(rules, Rule{ID: id, Key: key, Retired: true, Level: "", Text: ""})
		}
	}

	return rules
}
