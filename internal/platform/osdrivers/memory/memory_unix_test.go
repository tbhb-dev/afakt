// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package memory_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/memory"
)

func TestTotal(t *testing.T) {
	t.Parallel()

	// Every computer that runs this has more, and counts in whole pages.
	total, err := memory.Total()
	if err != nil || total <= 1<<30 || total%1024 != 0 {
		t.Errorf("got %d bytes, %v", total, err)
	}
}
