// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package lint

import (
	"path"
	"slices"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
)

// checkDeclared reports each requirement that an Architecture page links and
// names in no relation, once. Assembly follows only relations.
//
//nolint:exhaustruct_v5 // Link evidence needs only a destination and location.
func checkDeclared(page *domain.Page, corpus *domain.Corpus, emit Emit) {
	if page.Type() != "Architecture" {
		return
	}

	var known []string // Targets that a relation names, or that have a finding.
	for _, targets := range page.Relations() {
		known = append(known, targets...)
	}

	for _, link := range page.Links {
		target := path.Join(path.Dir(page.Path), linkPath(link.Target))
		if slices.Contains(known, target) {
			continue
		}

		if record := corpus.At(target); record != nil && record.Type() == "Requirement" {
			known = append(known, target)

			emit(Problem{
				At:      link.At,
				Got:     link.Target,
				Message: "No relation names the linked requirement " + target + ".",
			})
		}
	}
}
