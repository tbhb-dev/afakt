// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package processtest

import (
	"os"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

// Stop sends Ctrl-Break, which reaches a program whose command went through
// process.Interruptible.
func Stop(t *testing.T, target *os.Process) {
	t.Helper()

	err := process.Interrupt(t.Context(), target)
	if err != nil {
		t.Fatal(err)
	}
}
