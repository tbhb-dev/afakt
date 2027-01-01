// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package shell_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/shell"
)

// A POSIX shell takes a quoted program as it is.
func TestWordAndProgram(t *testing.T) {
	t.Parallel()

	const path, want = "/a folder/afakt-next", "'/a folder/afakt-next'"

	if got := shell.Word(path); got != want {
		t.Errorf("word: got %s, want %s", got, want)
	}

	if got := shell.Program(path); got != want {
		t.Errorf("program: got %s, want %s", got, want)
	}
}
