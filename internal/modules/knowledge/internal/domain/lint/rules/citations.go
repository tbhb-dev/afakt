// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rules

import (
	"strings"

	kb "go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	kblint "go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
)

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

	for _, page := range corpus.Pages {
		for _, rule := range page.Rules() {
			addTopic(topics, rule.ID)

			if !rule.Retired {
				active[rule.ID] = true

				continue
			}

			if earlier, exists := retired[rule.ID]; exists && earlier.Page <= page.Path {
				continue
			}

			retired[rule.ID] = kblint.Related{
				Page: page.Path,
				At:   page.Place(rule.Key),
				Note: "Retired here",
			}
		}
	}

	return active, retired, topics
}

func addTopic(topics map[string]bool, ruleID string) {
	if topic, _ := splitRuleID(ruleID); topic != "" {
		topics[topic] = true
	}
}
