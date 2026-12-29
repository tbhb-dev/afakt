// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Safety: only a whole ID in lowercase has a format, so no name or option passes as one.
func TestCommitFormat(t *testing.T) {
	t.Parallel()

	for commit, want := range map[string]string{
		strings.Repeat("a", 40): "sha1",
		strings.Repeat("0", 64): "sha256",
		strings.Repeat("a", 41): "",
		strings.Repeat("A", 40): "",
		"main":                  "",
		"":                      "",
	} {
		got := workload.CommitFormat(commit)
		if got != want {
			t.Errorf("CommitFormat(%q) = %q, want %q", commit, got, want)
		}
	}
}
