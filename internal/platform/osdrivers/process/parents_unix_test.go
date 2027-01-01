// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package process_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Claude Code is often a link to a file that's named after its version.
func TestParentsOfALink(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	link := filepath.Join(folder, "claude")
	check(t, os.Symlink(copyProgram(t, folder, "1.2.3"), link))

	self, err := os.Executable()
	check(t, err)

	found := parentsBelow(t, link, self)
	if len(found) == 0 || !slices.Contains(found[0].Names, "claude") {
		t.Fatalf("parents = %+v, want claude first", found)
	}

	t.Logf("a link named claude to a file named 1.2.3 is known by %q", found[0].Names)
}
