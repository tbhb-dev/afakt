// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package shell_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/shell"
)

// PowerShell takes a backslash in a path, and a quoted program after the call operator.
func TestWordAndProgram(t *testing.T) {
	t.Parallel()

	const path = `C:\a folder\afakt-next.exe`

	if got, want := shell.Word(path), "'"+path+"'"; got != want {
		t.Errorf("word: got %s, want %s", got, want)
	}

	if got, want := shell.Program(path), "& '"+path+"'"; got != want {
		t.Errorf("program: got %s, want %s", got, want)
	}
}
