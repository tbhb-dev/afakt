// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
)

func TestRetired(t *testing.T) {
	t.Parallel()

	for status, want := range map[string]bool{
		"retired": true, "deprecated": true, "wip": false, "approved": false, "": false,
	} {
		page := new(domain.Page)
		page.Data, page.Kind.StatusKey = map[string]any{"x-status": status}, "x-status"

		if got := page.Retired(); got != want {
			t.Errorf("%q: got %t", status, got)
		}
	}
}
