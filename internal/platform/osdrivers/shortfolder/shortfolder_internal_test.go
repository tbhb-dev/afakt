// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package shortfolder

import (
	"path/filepath"
	"strings"
	"testing"
)

// Bazel's temporary folder is too long for a socket on Windows, so a folder above it
// takes its place. The search is checked on every system.
func TestNearest(t *testing.T) {
	t.Parallel()

	short := filepath.Join(string(filepath.Separator), "home")
	long := filepath.Join(short, strings.Repeat("a", longestWindowsFolder), "tmp")
	root := filepath.VolumeName(short) + string(filepath.Separator)

	for _, test := range []struct{ folder, prefix, want string }{
		{short, "af", short},
		{long, "af", short},
		{short, strings.Repeat("p", longestWindowsFolder), root},
	} {
		if got := nearest(test.folder, test.prefix); got != test.want {
			t.Errorf("%s with %d bytes of prefix: got %s, want %s",
				test.folder, len(test.prefix), got, test.want)
		}
	}
}
