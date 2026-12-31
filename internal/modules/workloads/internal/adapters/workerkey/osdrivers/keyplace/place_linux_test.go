// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package keyplace_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerkey/osdrivers/keyplace"
)

func TestInFile(t *testing.T) {
	t.Parallel()

	if !keyplace.InFile() {
		t.Error("a worker on Linux keeps its key in a file")
	}
}
