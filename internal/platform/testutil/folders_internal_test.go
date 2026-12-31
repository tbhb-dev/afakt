// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package testutil

import (
	"path/filepath"
	"strings"
	"testing"
)

// The other systems have /tmp, whatever their temporary folder is.
func TestShortParentWithTmp(t *testing.T) {
	t.Parallel()

	if got := shortParent("linux", "/var/long/temporary", "af"); got != "/tmp" {
		t.Errorf("got %s, want /tmp", got)
	}
}

// Bazel's temporary folder is too long for a socket on Windows, so a folder above it
// takes its place.
func TestShortParent(t *testing.T) {
	t.Parallel()

	short := filepath.Join(string(filepath.Separator), "home")
	long := filepath.Join(short, strings.Repeat("a", longestWindowsFolder), "tmp")
	root := filepath.VolumeName(short) + string(filepath.Separator)

	for _, test := range []struct{ folder, prefix, want string }{
		{short, "af", short},
		{long, "af", short},
		{short, strings.Repeat("p", longestWindowsFolder), root},
	} {
		if got := shortParent("windows", test.folder, test.prefix); got != test.want {
			t.Errorf("%s with %d bytes of prefix: got %s, want %s",
				test.folder, len(test.prefix), got, test.want)
		}
	}
}
