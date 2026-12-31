// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package keyplace_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerkey/osdrivers/keyplace"
)

// No test here reaches the store, which is the login keychain.
func TestInFile(t *testing.T) {
	t.Parallel()

	if keyplace.InFile() {
		t.Error("a worker on macOS keeps its key in the Keychain")
	}
}
