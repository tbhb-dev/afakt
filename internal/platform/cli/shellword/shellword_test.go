// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package shellword_test

import (
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli/shellword"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/shell"
)

// A printed command is written for the system's shell.
func TestQuoteAndProgram(t *testing.T) {
	t.Parallel()

	const path = "/a folder/afakt-next"

	if got, want := shellword.Quote(path), shell.Word(path); got != want {
		t.Errorf("word: got %s, want %s", got, want)
	}

	if got, want := shellword.Program(path), shell.Program(path); got != want {
		t.Errorf("program: got %s, want %s", got, want)
	}
}
