// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releasefeed_test

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/releasefeed"
)

// Each installed afaktup trusts what this file says. Only a new signing ceremony
// changes it.
func TestRootDigest(t *testing.T) {
	t.Parallel()

	const want = "e106a5b3f107d65c42a0e8628ef5179c91067a8c57ebeced37e9b717343f8b67"

	for range 2 { // Whoever changes the first copy doesn't change the second.
		_, root := releasefeed.Published()
		if sum := sha256.Sum256(root); hex.EncodeToString(sum[:]) != want {
			t.Fatalf("1.root.json sha256 = %x, want %s", sum, want)
		}

		root[0]++
	}
}
