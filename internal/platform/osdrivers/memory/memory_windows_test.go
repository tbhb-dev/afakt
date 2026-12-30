// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package memory_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/memory"
)

func TestTotal(t *testing.T) {
	t.Parallel()

	total, err := memory.Total()
	if !errors.Is(err, errors.ErrUnsupported) || total != 0 {
		t.Errorf("got %d bytes, %v", total, err)
	}
}
