// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package idbytes_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/platform/idbytes"
)

// IDs of the same millisecond differ only in these bytes.
func TestNew(t *testing.T) {
	t.Parallel()

	seen := map[[10]byte]bool{}

	for range 1000 {
		random := idbytes.New()
		if seen[random] {
			t.Fatalf("got %x twice", random)
		}

		seen[random] = true
	}
}
