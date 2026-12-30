// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// The API writes a digest with its algorithm in front, in lowercase.
func TestDigest(t *testing.T) {
	t.Parallel()

	const want = "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

	if got := domain.Digest([]byte("abc")); got != want {
		t.Errorf("got %s", got)
	}
}
