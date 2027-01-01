// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rules

import (
	"path"
	"slices"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

// checkDeclared reports each requirement that an Architecture page links and
// names in no relation, once. Assembly follows only relations.
func checkDeclared(page *kb.Page, corpus *kb.Corpus, emit kblint.Emit) {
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

			emit(kblint.Problem{
				Page: "", At: link.At, Key: "", Got: link.Target,
				Message: "No relation names the linked requirement " + target + ".",
				Allowed: nil, Related: nil,
			})
		}
	}
}
