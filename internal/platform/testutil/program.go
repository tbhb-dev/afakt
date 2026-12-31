// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package testutil

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

const programMode = 0o700

// WriteProgram writes a stand-in program that only its owner can change.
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

// CopyTestProgram writes a copy of the running test program at path, as a stand-in for a
// tool on every system, Windows among them. The package's TestMain tells by the file's
// name what to play.
func CopyTestProgram(t *testing.T, path string) {
	t.Helper()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	content, err := fs.ReadFile(os.DirFS(filepath.Dir(self)), filepath.Base(self))
	if err != nil {
		t.Fatal(err)
	}

	WriteProgram(t, path, content)
}
