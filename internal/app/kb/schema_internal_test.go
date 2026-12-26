// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package kb

import (
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

// countingSchemas makes a new schema for each call.
type countingSchemas struct{}

type countedSchema struct {
	schemaFunc

	_ byte // Gives each schema its own address.
}

//nolint:ireturn // A fake compiler returns what the interface Schemas promises.
func (countingSchemas) Compile(kb.Files, *kblint.Set) (Schema, error) {
	return new(countedSchema), nil
}

// The workers ask at the same time, right after loading used the first schema.
func TestNextGivesEachCallerItsOwnSchema(t *testing.T) {
	t.Parallel()

	compiled := new(schemas)
	compiled.compiler = countingSchemas{}

	first, err := compiled.next()
	if err != nil {
		t.Fatal(err)
	}

	compiled.spare.Store(&first)

	var (
		group sync.WaitGroup
		got   [maxWorkers]Schema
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

	callers := make(map[Schema]bool)
	for _, schema := range got {
		callers[schema] = true
	}

	if len(callers) != len(got) || !callers[first] {
		t.Errorf("%d schemas for %d callers; reused the first one: %v",
			len(callers), len(got), callers[first])
	}
}
