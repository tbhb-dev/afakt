// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package keyplace_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/platform/keystore/osdrivers/keyplace"
)

func TestInFile(t *testing.T) {
	t.Parallel()

	if keyplace.InFile() {
		t.Error("a program on Windows keeps its key in the Credential Manager")
	}
}
