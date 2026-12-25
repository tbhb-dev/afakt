// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"os"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/kbcue"
	"go.tbhb.dev/afakt/internal/domain/kblint"
	"go.tbhb.dev/afakt/internal/domain/kblint/rules"
)

// The workers ask at the same time, right after loading used the first schema.
func TestNextGivesEachCallerItsOwnSchema(t *testing.T) {
	t.Parallel()

	set, err := kblint.NewSet(rules.All()...)
	if err != nil {
		t.Fatal(err)
	}

	compiled := new(schemas)
	compiled.set, compiled.files = set, make(map[string][]byte)

	for _, name := range []string{
		"docs/cue/schema.cue", "rules/docs/schemas/docs.cue",
		"rules/docs/schemas/frontmatter.schema.json",
	} {
		//nolint:gosec // Reads this test's own schemas.
		compiled.files[name], err = os.ReadFile("testdata/schemas/" + name)
		if err != nil {
			t.Fatal(err)
		}
	}

	first, err := compiled.next()
	if err != nil {
		t.Fatal(err)
	}

	compiled.spare.Store(first)

	var (
		group sync.WaitGroup
		got   [maxWorkers]*kbcue.Schema
	)

	for index := range got {
		group.Go(func() {
			schema, err := compiled.next()
			if err != nil {
				t.Error(err)
			}

			got[index] = schema
		})
	}

	group.Wait()

	callers := make(map[*kbcue.Schema]bool)
	for _, schema := range got {
		callers[schema] = true
	}

	if len(callers) != len(got) || !callers[first] {
		t.Errorf("%d schemas for %d callers; reused the first one: %v",
			len(callers), len(got), callers[first])
	}
}
