// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package keyplace_test

import (
	"runtime"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerkey/osdrivers/keyplace"
)

func TestInFile(t *testing.T) {
	t.Parallel()

	want := map[string]bool{"linux": true, "darwin": false, "windows": false}[runtime.GOOS]
	if keyplace.InFile() != want {
		t.Errorf("a worker on %s keeps its key in a file: %t, want %t",
			runtime.GOOS, keyplace.InFile(), want)
	}
}
