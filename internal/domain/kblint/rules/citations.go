// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rules

import (
	"fmt"
	"strings"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

const retiredRulesKey = "x-afakt-retired-rules"

//nolint:exhaustruct_v5 // Evidence needs a citation and, for retirement, its record.
func checkCitations(page *kb.Page, corpus *kb.Corpus, emit kblint.Emit) {
	if len(page.Citations) == 0 {
		return
	}

	active, retired, topics := ruleRegistry(corpus)

	for _, citation := range page.Citations {
		problem := kblint.Problem{At: citation.At, Key: citation.Key, Got: citation.ID}

		switch related, found := retired[citation.ID]; {
		case found:
			problem.Message = "Rule " + citation.ID + " is retired."
			problem.Related = []kblint.Related{related}
		case active[citation.ID], citation.InCode && !looksLikeRule(citation.ID, topics):
			continue
		default:
			problem.Message = "No readable rule file defines " + citation.ID + "."
		}

		emit(problem)
	}
}

func looksLikeRule(ruleID string, topics map[string]bool) bool {
	topic, number := splitRuleID(ruleID)

	return topics[topic] || strings.HasPrefix(number, "0")
}

func splitRuleID(ruleID string) (string, string) {
	topic, number, found := strings.CutLast(ruleID, "-")
	if !found {
		return "", ""
	}

	return topic, number
}

func ruleRegistry(corpus *kb.Corpus) (map[string]bool, map[string]kblint.Related, map[string]bool) {
	active := make(map[string]bool)
	retired := make(map[string]kblint.Related)
	topics := make(map[string]bool)

	for _, topic := range corpus.Pages {
		if topic.Unreadable != "" || !kb.IsRecord(topic.Path) || topic.Type() != "Rules" {
			continue
		}

		if topic.Status() != "retired" {
			rules, _ := topic.Data["x-afakt-rules"].(map[string]any)
			for ruleID := range rules {
				active[ruleID] = true
				addTopic(topics, ruleID)
			}
		}

		addRetiredRules(retired, topics, topic)
	}

	return active, retired, topics
}

func addRetiredRules(retired map[string]kblint.Related, topics map[string]bool, topic *kb.Page) {
	list, _ := topic.Data[retiredRulesKey].([]any)
	for index, value := range list {
		ruleID, ok := value.(string)
		if !ok {
			continue
		}

		addTopic(topics, ruleID)

		if earlier, exists := retired[ruleID]; exists && earlier.Page <= topic.Path {
			continue
		}

		key := fmt.Sprintf("%s[%d]", retiredRulesKey, index)
		retired[ruleID] = kblint.Related{
			Page: topic.Path,
			At:   topic.Place(key),
			Note: "Retired here",
		}
	}
}

func addTopic(topics map[string]bool, ruleID string) {
	if topic, _ := splitRuleID(ruleID); topic != "" {
		topics[topic] = true
	}
}
