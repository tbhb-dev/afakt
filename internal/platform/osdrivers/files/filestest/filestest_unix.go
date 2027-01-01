// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package filestest

import (
	"io/fs"
	"os"
	"testing"
)

// HasMode reports whether the file has these permission bits.
func HasMode(info fs.FileInfo, want fs.FileMode) bool { return info.Mode().Perm() == want }

const othersRead = 0o044 // The group and everybody else.

// LetOthersRead gives every user of the computer the right to read path.
func LetOthersRead(tb testing.TB, path string) {
	tb.Helper()

	info, err := os.Stat(path)
	if err == nil {
		err = os.Chmod(path, info.Mode().Perm()|othersRead)
	}

	if err != nil {
		tb.Fatal(err)
	}
}
