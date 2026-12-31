// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package processtest

import (
	"os"
	"syscall"
	"testing"
)

// Stop sends the signal that a service manager stops a program with.
func Stop(t *testing.T, target *os.Process) {
	t.Helper()

	err := target.Signal(syscall.SIGTERM)
	if err != nil {
		t.Fatal(err)
	}
}
