// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package testkit

import (
	"os"
	"syscall"
	"testing"
)

const programMode = 0o700

// WriteProgram writes a stand-in program that only its owner can change. A file in
// the checkout can be writable by its group, and afakt refuses such a program.
//
// Linux can't start a program that another process has open for writing, and a child
// that a parallel test starts would have it open for a moment.
func WriteProgram(t *testing.T, path string, content []byte) {
	t.Helper()

	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()

	//nolint:gosec // Nobody can start a stand-in for a tool without this bit.
	err := os.WriteFile(path, content, programMode)
	if err != nil {
		t.Fatal(err)
	}
}
