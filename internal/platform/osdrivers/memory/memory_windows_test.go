// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package memory_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/memory"
)

func TestTotal(t *testing.T) {
	t.Parallel()

	// Every computer that runs this has more.
	total, err := memory.Total()
	if err != nil || total <= 1<<30 {
		t.Errorf("got %d bytes, %v", total, err)
	}
}
